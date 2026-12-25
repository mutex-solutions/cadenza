package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// A backup brings back every link and account that was removed, taken down,
// disabled or deleted since it was made. SaveOpen writes what is open before
// the restore; whatever the restored database has open beyond that was closed
// in between. It lists what is open, not what was closed, because deleting an
// account leaves nothing to list.

// openFormat is the version of the file SaveOpen writes.
const openFormat = 1

// openFile is what SaveOpen writes: ids only, no link and no address.
type openFile struct {
	Format  int       `json:"open_links_format"`
	SavedAt time.Time `json:"saved_at"`
	// Links are the open copies' ids and when each last changed (unix ms).
	Links    map[string]int64 `json:"links"`
	Accounts []string         `json:"accounts"`
}

// Reopened is what a restored database has open that was closed when the file was saved.
type Reopened struct {
	SavedAt  time.Time         `json:"saved_at"`
	Links    []ReopenedLink    `json:"links"`
	Accounts []ReopenedAccount `json:"accounts"`
	// Older are links that were open but showed something newer.
	Older []ReopenedLink `json:"older"`
}

// ReopenedLink is one link. Path is left out for a copy sent to a person,
// whose link is a secret.
type ReopenedLink struct {
	ID       string `json:"id"`
	Account  string `json:"account"`
	Audience string `json:"audience"`
	Path     string `json:"path,omitempty"`
}

// ReopenedAccount is an account that was disabled or deleted.
type ReopenedAccount struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

func (t Target) readOpen(ctx context.Context) (sqlstore.OpenThings, error) {
	engine, db := t.engine()
	if engine == "sqlite" {
		return sqlite.ReadOpen(ctx, db)
	}
	return postgres.ReadOpen(ctx, db)
}

// SaveOpen writes which links and accounts are open in t to out, which must
// not exist yet, and returns how many of each.
func SaveOpen(ctx context.Context, t Target, out string, now time.Time) (links, accounts int, err error) {
	open, err := t.readOpen(ctx)
	if err != nil {
		return 0, 0, err
	}
	if len(open.Accounts) == 0 {
		return 0, 0, kernel.Conflict("this server has no account, so no link").WithFix("check the server's CADENZA_DATA_DIR and CADENZA_DATABASE")
	}
	saved := openFile{Format: openFormat, SavedAt: now.UTC(), Links: make(map[string]int64, len(open.Links))}
	for _, l := range open.Links {
		saved.Links[l.ID] = l.UpdatedAt
	}
	for _, a := range open.Accounts {
		saved.Accounts = append(saved.Accounts, a.ID)
	}
	b, err := json.Marshal(saved)
	if err != nil {
		return 0, 0, err
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, 0, fmt.Errorf("create the file: %w", err)
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return 0, 0, errors.Join(err, os.Remove(out))
	}
	return len(open.Links), len(open.Accounts), nil
}

func readOpenFile(file string) (openFile, error) {
	var saved openFile
	b, err := os.ReadFile(file)
	if err != nil {
		return saved, err
	}
	if err := json.Unmarshal(b, &saved); err != nil {
		return saved, fmt.Errorf("%s was not written by cadenza-server open-links save, or is cut off: %w", file, err)
	}
	if saved.Format != openFormat || saved.Links == nil || len(saved.Accounts) == 0 {
		return saved, kernel.Invalid("%s was not written by this version's cadenza-server open-links save", file)
	}
	return saved, nil
}

// against is what of open was closed, or newer, when f was saved.
func (f openFile) against(open sqlstore.OpenThings) (closed, older sqlstore.OpenThings, err error) {
	active := make(map[string]bool, len(f.Accounts))
	for _, id := range f.Accounts {
		active[id] = true
	}
	known := false
	for _, a := range open.Accounts {
		switch {
		case active[a.ID]:
			known = true
		case a.Role != account.RoleOwner: // the owner can't be disabled or deleted
			closed.Accounts = append(closed.Accounts, a)
		}
	}
	if !known {
		return closed, older, kernel.Conflict("none of this server's accounts is in the file: it was saved on another server").
			WithFix("use the file saved from this server before the restore")
	}
	for _, l := range open.Links {
		switch at, was := f.Links[l.ID]; {
		case !was:
			closed.Links = append(closed.Links, l)
		case at > l.UpdatedAt:
			older.Links = append(older.Links, l)
		}
	}
	return closed, older, nil
}

func (f openFile) reopened(closed, older sqlstore.OpenThings) Reopened {
	out := Reopened{SavedAt: f.SavedAt, Links: shownLinks(closed.Links), Older: shownLinks(older.Links), Accounts: []ReopenedAccount{}}
	for _, a := range closed.Accounts {
		out.Accounts = append(out.Accounts, ReopenedAccount{ID: a.ID, Email: a.Email})
	}
	return out
}

func shownLinks(links []sqlstore.OpenLink) []ReopenedLink {
	out := make([]ReopenedLink, 0, len(links))
	for _, l := range links {
		s := ReopenedLink{ID: l.ID, Account: l.Owner, Audience: l.Audience}
		if l.Audience == sharingdomain.AudiencePublic {
			s.Path = "/p/" + l.Slug
		}
		out = append(out, s)
	}
	return out
}

// CheckOpen lists what t has open that was closed when file was saved, and
// changes nothing.
func CheckOpen(ctx context.Context, t Target, file string) (Reopened, error) {
	saved, err := readOpenFile(file)
	if err != nil {
		return Reopened{}, err
	}
	open, err := t.readOpen(ctx)
	if err != nil {
		return Reopened{}, err
	}
	closed, older, err := saved.against(open)
	if err != nil {
		return Reopened{}, err
	}
	return saved.reopened(closed, older), nil
}

// CloseAgain closes what CheckOpen lists: it removes the links and disables
// the accounts. The links that show something older are removed only with
// withOlder. The server must be stopped, and the database is not migrated.
func CloseAgain(ctx context.Context, t Target, file string, withOlder bool, now time.Time) (Reopened, error) {
	saved, err := readOpenFile(file)
	if err != nil {
		return Reopened{}, err
	}
	var out Reopened
	pick := func(open sqlstore.OpenThings) (sqlstore.OpenThings, error) {
		closed, older, err := saved.against(open)
		if err != nil {
			return closed, err
		}
		out = saved.reopened(closed, older)
		if withOlder {
			closed.Links = append(closed.Links, older.Links...)
		}
		return closed, nil
	}
	engine, db := t.engine()
	if engine == "sqlite" {
		err = sqlite.CloseOpen(ctx, db, now, pick)
	} else {
		err = postgres.CloseOpen(ctx, db, now, pick)
	}
	return out, err
}
