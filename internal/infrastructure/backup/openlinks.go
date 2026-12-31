package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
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
// in between. A share link can stay open to everyone but a particular
// person, so the list includes personal restrictions too.

// openFormat is the version of the file SaveOpen writes.
const openFormat = 1

// openFile is what SaveOpen writes: ids and checksums, no link and no address,
// but for the addresses of what is taken down and the email addresses that
// want no invitations.
type openFile struct {
	RemovedHelpers   []sqlstore.RemovedHelper `json:"removed_helpers"`
	UnmatchedHelpers map[string]bool          `json:"unmatched_helpers,omitempty"`
	BlockedHelpers   map[string]bool          `json:"blocked_helpers,omitempty"`
	checksum         string                   // identifies a retry of this exact list
	Access           map[string]bool          `json:"access"`
	Format           int                      `json:"open_links_format"`
	SavedAt          time.Time                `json:"saved_at"`
	// Server tells this server and its backups from every other server.
	Server   string               `json:"server"`
	Links    map[string]savedLink `json:"links"` // by the copy's id
	Accounts []string             `json:"accounts"`
	Shares   []sqlstore.OpenShare `json:"shares"` // nil if the list predates Share; [] means nobody
	// Kinds are what Access covers. This and what follows is nil in a list from before v0.3.26.
	Kinds   []string              `json:"access_kinds"`
	Stops   []sqlstore.InviteStop `json:"invite_stops"`
	Answers []sqlstore.CopyAnswer `json:"library"` // only of who doesn't have the copy any more
}

type savedLink struct {
	Text string   `json:"text"`
	Down []string `json:"down,omitempty"`
	// At is the checksum of its address; files from before v0.3.9 have none.
	At string `json:"at,omitempty"`
	// Shut is a page that was switched off or had ended, Ends when an open one does.
	Shut bool  `json:"shut,omitempty"`
	Ends int64 `json:"ends,omitempty"`
}

func saveLink(l sqlstore.OpenLink, now time.Time) savedLink {
	at := sha256.Sum256([]byte(l.Path()))
	s := savedLink{Text: l.Text, Down: l.Down, At: hex.EncodeToString(at[:]), Shut: l.Page.Shut(now)}
	if !l.Page.EndsAt.IsZero() {
		s.Ends = kernel.Millis(l.Page.EndsAt)
	}
	return s
}

// serverOf names a server by when it was set up: its owner has the same id on
// every server.
func serverOf(open sqlstore.OpenThings) string {
	for _, a := range open.Accounts {
		if a.Role == account.RoleOwner {
			return fmt.Sprintf("%s/%d", a.ID, a.CreatedAt)
		}
	}
	return ""
}

// Reopened is what a restored database has open that was closed when the file was saved.
type Reopened struct {
	Access   map[string]int    `json:"access,omitzero"`
	SavedAt  time.Time         `json:"saved_at"`
	Links    []ReopenedLink    `json:"links"`
	Accounts []ReopenedAccount `json:"accounts"`
	// Older are links that were open but showed another text or were to end
	// at another time.
	Older         []ReopenedLink `json:"older"`
	Shares        []ShareChange  `json:"shares"`
	MissingShares []ShareChange  `json:"missing_shares"`
	// Library is what people had turned down, taken out or lost.
	Library       []LibraryChange `json:"library"`
	InviteStops   StopChanges     `json:"invite_stops"`
	Warning       string          `json:"warning,omitempty"`
	PeopleRemoved int             `json:"people_removed"`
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

func (t Target) readOpen(ctx context.Context, limits []sqlstore.OpenShare) (sqlstore.OpenThings, error) {
	engine, db := t.engine()
	if engine == "sqlite" {
		return sqlite.ReadOpen(ctx, db, limits)
	}
	return postgres.ReadOpen(ctx, db, limits)
}

// SaveOpen writes which links and accounts are open in t to out, which must
// not exist yet, and returns how many of each.
func SaveOpen(ctx context.Context, t Target, out string, now time.Time) (links, accounts int, err error) {
	open, err := t.readOpen(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	server := serverOf(open)
	if server == "" {
		return 0, 0, kernel.Conflict("this server has no owner, so no link").WithFix("check the server's CADENZA_DATA_DIR and CADENZA_DATABASE")
	}
	saved := openFile{Access: make(map[string]bool, len(open.Access)), Format: openFormat, SavedAt: now.UTC(), Server: server, Links: make(map[string]savedLink, len(open.Links))}
	saved.saveHelpers(open)
	for _, a := range open.Access {
		saved.Access[a.Stamp] = true
	}
	for _, l := range open.Links {
		s := saveLink(l, now)
		saved.Links[l.ID] = s
		if !s.Shut && !slices.Contains(l.Down, l.Path()) {
			links++
		}
	}
	for _, a := range open.Accounts {
		saved.Accounts = append(saved.Accounts, a.ID)
	}
	links += saved.saveShares(open.Shares)
	saved.saveAnswers(open)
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
	return links, len(open.Accounts), nil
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
	if saved.Format != openFormat || saved.Links == nil || saved.Server == "" {
		return saved, kernel.Invalid("%s was not written by this version's cadenza-server open-links save", file)
	}
	sum := sha256.Sum256(b)
	saved.checksum = hex.EncodeToString(sum[:])
	return saved, nil
}

// against is what of open was closed, or showed another text or end, when f was
// saved. What was made or changed later, on a server that runs again, was not.
func (f openFile) against(open sqlstore.OpenThings, withOlder bool) (closed sqlstore.OpenThings, out Reopened, err error) {
	if serverOf(open) != f.Server {
		return closed, out, kernel.Conflict("the file was saved on another server").
			WithFix("use the file saved from this server before the restore")
	}
	active := make(map[string]bool, len(f.Accounts))
	for _, id := range f.Accounts {
		active[id] = true
	}
	since := f.SavedAt.UnixMilli()
	for _, a := range open.Accounts {
		if !active[a.ID] && a.Role != account.RoleOwner && a.CreatedAt <= since { // the owner can't be disabled or deleted
			closed.Accounts = append(closed.Accounts, a)
		}
	}
	var older []sqlstore.OpenLink
	for _, l := range open.Links {
		switch wasClosed, wasOther := f.linkThen(l); {
		case wasClosed:
			closed.Links = append(closed.Links, l)
		case wasOther:
			older = append(older, l)
		}
	}
	out = f.reopened(closed, older)
	closed.Shares = f.compareShares(open.Shares, &out)
	var missing []string
	if f.Access == nil {
		missing = append(missing, "This list cannot check sign-ins or machines.")
	} else {
		f.compareAccess(open, &closed, &out)
	}
	f.compareHelpers(open, &closed, &out)
	out.Library = []LibraryChange{}
	if f.Stops == nil || f.Answers == nil {
		missing = append(missing, "This list cannot check invitations, who stopped them, or what people took out of their library.")
	} else {
		f.compareAnswers(open, &closed, &out)
	}
	if len(missing) > 0 {
		out.Warning += " " + strings.Join(missing, " ") + " Use a new list from the later database."
	}
	out.Warning = strings.TrimSpace(out.Warning)
	if withOlder {
		closed.Links = append(closed.Links, older...)
	}
	return closed, out, nil
}

// linkThen is whether a link that may be open now was closed when f was
// saved, or else had another text or end.
func (f openFile) linkThen(l sqlstore.OpenLink) (closed, other bool) {
	is := saveLink(l, f.SavedAt)
	if is.Shut {
		return false, false
	}
	since := f.SavedAt.UnixMilli()
	was, listed := f.Links[l.ID]
	if !listed {
		return l.CreatedAt <= since, false
	}
	// The restore opened again a page, or a file in it, that was taken down.
	up := slices.ContainsFunc(was.Down, func(path string) bool { return !slices.Contains(l.Down, path) })
	// A page whose link was reset is open at the old link again.
	moved := was.At != "" && was.At != is.At
	return up || was.Shut || moved, (was.Text != is.Text || was.Ends != is.Ends) && l.UpdatedAt <= since
}

func (f openFile) reopened(closed sqlstore.OpenThings, older []sqlstore.OpenLink) Reopened {
	out := Reopened{SavedAt: f.SavedAt, Links: shownLinks(closed.Links), Older: shownLinks(older), Accounts: []ReopenedAccount{}}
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
			s.Path = l.Path()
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
	open, err := t.readOpen(ctx, saved.limits())
	if err != nil {
		return Reopened{}, err
	}
	_, out, err := saved.against(open, false)
	return out, err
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
		closed, report, err := saved.against(open, withOlder)
		out = report
		for _, s := range closed.Shares {
			if s.Remove && s.Person != "" {
				out.PeopleRemoved++
			}
		}
		return closed, err
	}
	engine, db := t.engine()
	if engine == "sqlite" {
		err = sqlite.CloseOpen(ctx, db, now, saved.limits(), pick)
	} else {
		err = postgres.CloseOpen(ctx, db, now, saved.limits(), pick)
	}
	return out, err
}

func (f openFile) compareAccess(open sqlstore.OpenThings, closed *sqlstore.OpenThings, out *Reopened) {
	since := f.SavedAt.UnixMilli()
	out.Access = map[string]int{}
	for _, a := range open.Access {
		if a.CreatedAt > since || f.Access[a.Stamp] || !f.covers(a.Kind) {
			continue
		}
		if a.Kind == "owner_password" {
			// Reset changes the password but not the owner's creation date.
			if open.PasswordClosedFor == f.checksum {
				continue
			}
			closed.PasswordClosedFor = f.checksum
			out.Warning += " After closing, set a new owner password with cadenza-server owner reset-password."
		}
		closed.Access = append(closed.Access, a)
		out.Access[a.Kind]++
	}
}
