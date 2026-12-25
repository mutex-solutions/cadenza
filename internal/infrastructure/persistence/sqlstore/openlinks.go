package sqlstore

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// Which links and accounts of a database are open. Going back to an older
// version reads and changes a database that version made, so everything here
// uses only tables and columns that never changed since they were added
// (0008, 0011 and 0014), and migrates nothing.

// OpenLink is a copy whose page opens: not removed, and no report keeps it or
// one of its files down.
type OpenLink struct {
	ID, Owner, Audience, Slug string
	UpdatedAt                 int64 // unix milliseconds
}

// OpenAccount is an account that is not disabled.
type OpenAccount struct{ ID, Email, Role string }

// OpenThings are a database's open links and accounts. The links of a
// disabled account are among them: they open again with the account.
type OpenThings struct {
	Links    []OpenLink
	Accounts []OpenAccount
}

// ReadOpen reads what is open in db at one moment, changing nothing.
func ReadOpen(ctx context.Context, db *sql.DB, d Dialect) (OpenThings, error) {
	opts := &sql.TxOptions{ReadOnly: true}
	if d == Postgres {
		opts.Isolation = sql.LevelRepeatableRead
	}
	tx, err := db.BeginTx(ctx, opts)
	if err != nil {
		return OpenThings{}, kernel.Internal(err, "begin reading")
	}
	defer func() { _ = tx.Rollback() }()
	return openThings(ctx, tx, d)
}

func openThings(ctx context.Context, q Querier, d Dialect) (OpenThings, error) {
	var out OpenThings
	if err := refuseHiddenRows(ctx, q, d); err != nil {
		return out, err
	}
	down := map[string]bool{} // by slug
	err := eachRow(ctx, q, `SELECT path FROM reports WHERE status IN ('`+legal.ReportDisabled+`', '`+legal.ReportCountered+`', '`+legal.ReportUpheld+`')`, nil,
		func(rows *sql.Rows) error {
			var path string
			err := rows.Scan(&path)
			if parts := strings.Split(strings.TrimPrefix(path, "/"), "/"); len(parts) > 1 {
				down[parts[1]] = true
			}
			return err
		})
	if err != nil {
		return out, kernel.Internal(err, "read what is taken down")
	}
	err = eachRow(ctx, q, `SELECT id, owner_id, audience, slug, updated_at FROM copies WHERE removed_at IS NULL ORDER BY id`, nil, func(rows *sql.Rows) error {
		var l OpenLink
		err := rows.Scan(&l.ID, &l.Owner, &l.Audience, &l.Slug, &l.UpdatedAt)
		if !down[l.Slug] {
			out.Links = append(out.Links, l)
		}
		return err
	})
	if err != nil {
		return out, kernel.Internal(err, "read the open links")
	}
	err = eachRow(ctx, q, `SELECT id, email, role FROM accounts WHERE suspended_at IS NULL ORDER BY id`, nil, func(rows *sql.Rows) error {
		var a OpenAccount
		err := rows.Scan(&a.ID, &a.Email, &a.Role)
		out.Accounts = append(out.Accounts, a)
		return err
	})
	if err != nil {
		return out, kernel.Internal(err, "read the accounts")
	}
	return out, nil
}

// CloseOpen removes the links and disables the accounts that pick chooses of
// what is open in db, in one transaction. The sender's record of a link is
// closed with it, so Share shows it removed and Keep in sync leaves it alone.
// The caller holds the claim of a stopped server.
func CloseOpen(ctx context.Context, db *sql.DB, d Dialect, at time.Time, pick func(OpenThings) (OpenThings, error)) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return kernel.Internal(err, "begin closing")
	}
	defer func() { _ = tx.Rollback() }()
	open, err := openThings(ctx, tx, d)
	if err != nil {
		return err
	}
	picked, err := pick(open)
	if err != nil {
		return err
	}
	now, id := placeholder(d, 1), placeholder(d, 2)
	run := func(id string, statements ...string) error {
		for _, q := range statements {
			if _, err := tx.ExecContext(ctx, q, at.UnixMilli(), id); err != nil {
				return kernel.Internal(err, "close what was closed before")
			}
		}
		return nil
	}
	for _, l := range picked.Links {
		if err := run(l.ID, "UPDATE copies SET removed_at = "+now+" WHERE removed_at IS NULL AND id = "+id, //nolint:gosec // only placeholders are added
			"UPDATE sent_copies SET removed_at = "+now+" WHERE removed_at IS NULL AND copy_id = "+id); err != nil { //nolint:gosec // only placeholders are added
			return err
		}
	}
	for _, a := range picked.Accounts {
		//nolint:gosec // only placeholders are added
		if err := run(a.ID, "UPDATE accounts SET suspended_at = "+now+" WHERE suspended_at IS NULL AND role <> '"+account.RoleOwner+"' AND id = "+id); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return kernel.Internal(err, "close what was closed before")
	}
	return nil
}
