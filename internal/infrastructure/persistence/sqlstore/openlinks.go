package sqlstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// Which links and accounts of a database are open. Going back to an older
// version reads and changes a database that version made, so everything here
// uses only tables and columns that never changed since they were added
// (0008, 0011 and 0014), looks first whether a page can be shut (0069), and
// migrates nothing.

// OpenLink is a copy that was not removed. A report can keep its page or some
// of its files down.
type OpenLink struct {
	ID, Owner, Audience, Slug string
	Text                      string // the SHA-256 of all it shows
	CreatedAt, UpdatedAt      int64  // unix milliseconds
	Down                      []string
	// Page is the end and the switch of a public page; the zero one on a
	// database from before pages had them.
	Page sharingdomain.Page
}

// Path is the address of its page on this server.
func (l OpenLink) Path() string {
	if l.Audience == sharingdomain.AudiencePublic {
		return "/p/" + l.Slug
	}
	return "/s/" + l.Slug
}

// OpenAccount is an account that is not disabled.
type OpenAccount struct {
	ID, Email, Role string
	CreatedAt       int64 // unix milliseconds
}

// OpenThings are a database's open links and accounts. The links of a
// disabled account are among them: they open again with the account.
type OpenThings struct {
	Helpers           []OpenHelper
	RemovedHelpers    []RemovedHelper
	PasswordClosedFor string // checksum of the list that cleared the owner password
	Access            []OpenAccess
	Links             []OpenLink
	Accounts          []OpenAccount
	Shares            []OpenShare // nil before 0070
	Answers           []CopyAnswer
	Stops             []InviteStop
	StopsClosedFor    string // checksum of the list whose stops are in force
}

// ReadOpen reads what is open in db at one moment, changing nothing.
func ReadOpen(ctx context.Context, db *sql.DB, d Dialect, limits []OpenShare) (OpenThings, error) {
	opts := &sql.TxOptions{ReadOnly: true}
	if d == Postgres {
		opts.Isolation = sql.LevelRepeatableRead
	}
	tx, err := db.BeginTx(ctx, opts)
	if err != nil {
		return OpenThings{}, Fault(err, "begin reading")
	}
	defer func() { _ = tx.Rollback() }()
	return openThings(ctx, tx, d, limits)
}

func openThings(ctx context.Context, q Querier, d Dialect, limits []OpenShare) (OpenThings, error) {
	var out OpenThings
	if err := refuseHiddenRows(ctx, q, d); err != nil {
		return out, err
	}
	down := map[string][]string{} // what is taken down, by the page it is or belongs to
	err := eachRow(ctx, q, `SELECT path FROM reports WHERE status IN ('`+legal.ReportDisabled+`', '`+legal.ReportCountered+`', '`+legal.ReportUpheld+`')`, nil,
		func(rows *sql.Rows) error {
			var path string
			err := rows.Scan(&path)
			if parts := strings.SplitN(path, "/", 4); len(parts) > 2 { // "", "p", the slug and the rest
				page := strings.Join(parts[:3], "/")
				down[page] = append(down[page], path)
			}
			return err
		})
	if err != nil {
		return out, Fault(err, "read what is taken down")
	}
	shuts, err := pagesShut(ctx, q, d)
	if err != nil {
		return out, err
	}
	err = eachRow(ctx, q, `SELECT id, owner_id, audience, slug, content, created_at, updated_at, `+shuts+` FROM copies WHERE removed_at IS NULL ORDER BY id`, nil, func(rows *sql.Rows) error {
		var l OpenLink
		var content sql.RawBytes
		var ends, off int64
		err := rows.Scan(&l.ID, &l.Owner, &l.Audience, &l.Slug, &content, &l.CreatedAt, &l.UpdatedAt, &ends, &off)
		sum := sha256.Sum256(content)
		if ends > 0 {
			l.Page.EndsAt = kernel.FromMillis(ends)
		}
		if off > 0 {
			l.Page.OffAt = kernel.FromMillis(off)
		}
		l.Text, l.Down = hex.EncodeToString(sum[:]), down[l.Path()]
		out.Links = append(out.Links, l)
		return err
	})
	if err != nil {
		return out, Fault(err, "read the open links")
	}
	err = eachRow(ctx, q, `SELECT id, email, role, created_at FROM accounts WHERE suspended_at IS NULL ORDER BY id`, nil, func(rows *sql.Rows) error {
		var a OpenAccount
		err := rows.Scan(&a.ID, &a.Email, &a.Role, &a.CreatedAt)
		out.Accounts = append(out.Accounts, a)
		return err
	})
	if err != nil {
		return out, Fault(err, "read the accounts")
	}
	if err = readAccess(ctx, q, d, &out); err != nil {
		return out, Fault(err, "read sign-ins and machines")
	}
	if err = readHelpers(ctx, q, d, &out); err != nil {
		return out, Fault(err, "read computers for keys")
	}
	if err = readAnswers(ctx, q, d, &out); err != nil {
		return out, err
	}
	if err = readStops(ctx, q, &out); err != nil {
		return out, err
	}
	err = openShares(ctx, q, d, down, &out)
	if err == nil && out.Shares != nil {
		err = missingPeople(ctx, q, d, limits, &out)
	}
	return out, err
}

// pagesShut is what to select from copies for a page's end and switch: zeros
// where the database is from before 0069.
func pagesShut(ctx context.Context, q Querier, d Dialect) (string, error) {
	cols, err := Columns(ctx, q, d, "copies")
	if err != nil || !slices.ContainsFunc(cols, func(c Column) bool { return c.Name == "off_at" }) {
		return "0, 0", err
	}
	return "ends_at, off_at", nil
}

// CloseOpen removes the links and disables the accounts that pick chooses of
// what is open in db, in one transaction. The sender's record of a link is
// closed with it, so Share shows it removed and Keep in sync leaves it alone.
// The caller holds the claim of a stopped server.
func CloseOpen(ctx context.Context, db *sql.DB, d Dialect, at time.Time, limits []OpenShare, pick func(OpenThings) (OpenThings, error)) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Fault(err, "begin closing")
	}
	defer func() { _ = tx.Rollback() }()
	open, err := openThings(ctx, tx, d, limits)
	if err != nil {
		return err
	}
	picked, err := pick(open)
	if err != nil {
		return err
	}
	p := func(n int) string { return placeholder(d, n) }
	run := func(q string, args ...any) error {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return Fault(err, "close what was closed before")
		}
		return nil
	}
	now := at.UnixMilli()
	if err := closePicked(picked, now, d, p, run); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return Fault(err, "close what was closed before")
	}
	return nil
}

func closePicked(picked OpenThings, now int64, d Dialect, p func(int) string, run func(string, ...any) error) error {
	if err := closeHelpers(picked, now, run); err != nil {
		return err
	}
	for _, a := range picked.Access {
		if err := closeAccess(a, now, run); err != nil {
			return err
		}
	}
	if picked.PasswordClosedFor != "" {
		if err := run(`INSERT INTO settings(key,value) VALUES ('password_closed_for',$1)
			ON CONFLICT(key) DO UPDATE SET value=excluded.value`, picked.PasswordClosedFor); err != nil {
			return err
		}
	}
	if err := closeAnswers(picked, now, d, run); err != nil {
		return err
	}
	for _, l := range picked.Links {
		if err := run("UPDATE copies SET removed_at = "+p(1)+" WHERE removed_at IS NULL AND id = "+p(2), now, l.ID); err != nil {
			return err
		}
		// The sender's record names a copy sent to a person by copy_id, and a
		// public link by the id its share host gave it, also when that is this server.
		if err := run("UPDATE sent_copies SET removed_at = "+p(1)+", updated_at = "+p(2)+" WHERE removed_at IS NULL AND (copy_id = "+p(3)+
			" OR remote_id = "+p(4)+")", now, now, l.ID, l.ID); err != nil {
			return err
		}
	}
	for _, s := range picked.Shares {
		if err := closeShare(s, now, d, run); err != nil {
			return err
		}
	}
	for _, a := range picked.Accounts {
		if err := run("UPDATE accounts SET suspended_at = "+p(1)+" WHERE suspended_at IS NULL AND role <> '"+account.RoleOwner+"' AND id = "+p(2), now, a.ID); err != nil {
			return err
		}
	}
	return nil
}
