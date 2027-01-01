package account

import (
	"context"
	"io"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Repo is the storage accounts need. Get* methods return a kernel NotFound
// error when nothing matches.
type Repo interface {
	library.MemberRequests
	// LockOwner serializes count-then-insert limits for one account in this
	// transaction (Postgres advisory lock; a no-op on SQLite).
	LockOwner(ctx context.Context, owner kernel.OwnerID) error
	// LockOwners is LockOwner for several accounts, always in the same order,
	// so that two transactions never wait for each other.
	LockOwners(ctx context.Context, owners ...kernel.OwnerID) error
	// CheckAccount refuses an account that was deleted or suspended, for a
	// change that stores something for it, in the change's transaction.
	CheckAccount(ctx context.Context, owner kernel.OwnerID) error
	CreateAccount(ctx context.Context, a *Account) error
	GetAccount(ctx context.Context, id kernel.OwnerID) (*Account, error)
	// GetTwoAccounts reads two different accounts at one moment; NotFound when
	// either is missing.
	GetTwoAccounts(ctx context.Context, a, b kernel.OwnerID) (first, second *Account, err error)
	GetProfile(ctx context.Context, owner kernel.OwnerID) (sharingdomain.Profile, error)
	// GetAccountByEmail finds an account by its verified address; pending
	// addresses never match.
	GetAccountByEmail(ctx context.Context, email string) (*Account, error)
	ListAccounts(ctx context.Context) ([]Account, error)
	CountAccounts(ctx context.Context) (int64, error)
	SuspendedAccounts(ctx context.Context) ([]kernel.OwnerID, error)
	// SetRole and SetSuspended change an account that is not the owner;
	// false when there is none.
	SetRole(ctx context.Context, id kernel.OwnerID, role string) (bool, error)
	SetSuspended(ctx context.Context, id kernel.OwnerID, at *time.Time) (bool, error)
	// OwnersWithoutAccount are v0.1 owners (password sign-in) with no account
	// row yet: the first run's, or one made by `cadenza-server owner`.
	OwnersWithoutAccount(ctx context.Context) ([]Account, error)

	// Usage counts artifacts (including reserved drafts), stored bytes and live machines: of one account,
	// or of every account by id.
	Usage(ctx context.Context, id kernel.OwnerID) (Usage, error)
	AllUsage(ctx context.Context) (map[kernel.OwnerID]Usage, error)
	// MostBytes is all an account stores without its templates and blocks, also
	// the files nothing uses: never less than what Usage counts of it, and
	// quicker to add up.
	MostBytes(ctx context.Context, id kernel.OwnerID) (int64, error)
	// Heads reads the catalog names an import joins.
	Heads(context.Context, kernel.OwnerID) ([]catalogdomain.Head, error)
	// Stored is every file and every version of a template or block the
	// account has: an import leaves those as they are.
	Stored(ctx context.Context, id kernel.OwnerID) (map[StoredKey]bool, error)
	// StoredBytes is the stored bytes of all accounts together, each
	// account's as Usage counts them.
	StoredBytes(ctx context.Context) (int64, error)
	// LastActive is when each account last used a browser, phone, machine
	// or agent session; accounts that never did are missing.
	LastActive(ctx context.Context) (map[kernel.OwnerID]time.Time, error)
	// QuotaFor returns zero limits when the account has no override.
	QuotaFor(ctx context.Context, id kernel.OwnerID) (Quota, error)
	// AllQuotas are the accounts with their own limits.
	AllQuotas(ctx context.Context) (map[kernel.OwnerID]Quota, error)
	SetQuota(ctx context.Context, id kernel.OwnerID, q Quota, at time.Time) error
	DeleteQuota(ctx context.Context, id kernel.OwnerID) error

	CreateInviteLink(ctx context.Context, link InviteLink, hash string, at time.Time) error
	InviteLinks(ctx context.Context) ([]InviteLink, error)
	// CheckInviteLink refuses, as UseInviteLink does, a link nobody can join by:
	// also one whose maker is suspended or no admin.
	CheckInviteLink(ctx context.Context, hash string, now time.Time) error
	EndInviteLink(ctx context.Context, id string) error
	CreateInvite(ctx context.Context, i *Invite) error
	// GetInviteByToken also says whether the sender is out (SenderOut).
	GetInviteByToken(ctx context.Context, tokenHash string) (*Invite, error)
	OpenInvites(ctx context.Context, now time.Time) ([]Invite, error)
	CountInvitesSince(ctx context.Context, by kernel.OwnerID, since time.Time) (int64, error)
	// CloseInvite closes an open invite; false if it was closed already.
	CloseInvite(ctx context.Context, id string, at time.Time) (bool, error)
	// AcceptInvite closes an open invite for the account it made; false if it
	// was closed already or its sender is suspended or no admin now.
	AcceptInvite(ctx context.Context, id string, by kernel.OwnerID, at time.Time) (bool, error)
	CloseInvitesTo(ctx context.Context, email string, at time.Time) error
	InviteStopped(ctx context.Context, email string) (bool, error)
	AddInviteStop(ctx context.Context, email string, at time.Time) error
	// RemoveInviteStop lifts the stop of an address; nothing when there is none.
	RemoveInviteStop(ctx context.Context, email string) error
	// CancelShareInvites ends the open invites to artifacts and copies an
	// address has.
	CancelShareInvites(ctx context.Context, email string, at time.Time) error
	// EndMailedShares ends the artifacts, copies and pages given to an address
	// that wait for the account with it. What came by its handle goes on waiting,
	// and who gave it reads the same as before.
	EndMailedShares(ctx context.Context, email string, at time.Time) ([]EndedShare, error)

	CreateAccountReport(ctx context.Context, r *Report) error
	GetAccountReport(ctx context.Context, id string) (*Report, error)
	ListAccountReports(ctx context.Context) ([]Report, error)
	CountOpenAccountReports(ctx context.Context) (int64, error)
	// OpenAccountReportOn is the id of the first open report of that kind
	// about targetRef with that snapshot which by sent.
	OpenAccountReportOn(ctx context.Context, by kernel.OwnerID, kind, targetRef, snapshot string) (string, error)
	// AddToAccountReport replaces an open report's reason and the older
	// version its reporter had open; false if it is closed.
	AddToAccountReport(ctx context.Context, id, reason string, seen int) (bool, error)
	// ClaimAccountReport makes admin the open report's handler unless another
	// active admin is, other than the account the report is about.
	ClaimAccountReport(ctx context.Context, id string, admin kernel.OwnerID) error
	// ReleaseAccountReports leaves the open reports admin handles to the others.
	ReleaseAccountReports(ctx context.Context, admin kernel.OwnerID) error
	// CloseAccountReport returns false if the report is no longer open
	// or its handler has changed.
	CloseAccountReport(ctx context.Context, id string, handler kernel.OwnerID, status, note string, at time.Time) (bool, error)

	// RemoveCopy removes a copy sent from this server, unless it is gone
	// already.
	RemoveCopy(ctx context.Context, id string, at time.Time) error
	// What a removal after a report changes beside a copy: the artifact it was
	// about, and the trace of the artifact a copy was made of.
	TakeDownArtifact(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error)
	HoldArtifact(ctx context.Context, owner kernel.OwnerID, id string) error
	CloseHeldPages(ctx context.Context, owner kernel.OwnerID, artifactID string, at time.Time) ([]string, error)
	RemoveSent(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error
	ListActiveSent(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]sharingdomain.Sent, error)
	AddTrace(ctx context.Context, l librarydomain.TraceLine) error

	// Handles are the live handles by account.
	Handles(ctx context.Context) (map[kernel.OwnerID]string, error)
	// TakeHandle takes a live handle away for good, writes it into the
	// person's security log, and reports false when it isn't theirs now.
	TakeHandle(ctx context.Context, id kernel.OwnerID, handle string, at time.Time) (bool, error)

	AddAction(ctx context.Context, a *Action) error
	// ListActions returns at most limit entries of the log before the cursor
	// (nil for the newest), newest first.
	ListActions(ctx context.Context, before *ActionCursor, limit int) ([]Action, error)
	// ActedSince reports whether the log says that actor did action to target
	// after since.
	ActedSince(ctx context.Context, actor kernel.OwnerID, action, target string, since time.Time) (bool, error)

	// Settings of the server, inside a transaction with the rest.
	Settings
}

// StoredKey names a file ("file", its hash, 0) or a version of a template or
// block (its kind, name and version) in one account.
type StoredKey struct {
	Kind, Name string
	Version    int
}

// EndedShare is something that waited for a person and doesn't any more: an
// artifact's id or a copy's.
type EndedShare struct {
	Person kernel.OwnerID
	ID     string
}

// Store runs fn in one transaction.
type Store interface {
	Repo
	InTx(ctx context.Context, fn func(Repo) error) error
}

// Settings are the server's own settings (the mode).
type Settings interface {
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}

// Place names the open database, so that a copy of it is told from the
// original.
type Place func(ctx context.Context) (string, error)

// Mail is one email. HTML, when set, is the rich version of Text; the mailer
// sends both parts, and sends Text alone when HTML is empty.
type Mail struct {
	ReplyTo string // optional; absent on ordinary notifications
	To      string
	Subject string
	Text    string
	HTML    string
}

// Mailer sends email. Enabled is false when the server has no way to send;
// invites then show their link to copy.
type Mailer interface {
	Enabled() bool
	Send(ctx context.Context, m Mail) error
}

// Row is one table row in an export, by column name.
type Row map[string]any

// Table is one table's rows.
type Table struct {
	Name string
	Rows []Row
}

// Renderer turns Markdown into sanitized HTML. Import re-renders stored HTML
// from its Markdown source instead of trusting the archive's copy.
type Renderer interface {
	Render(markdown string) string
}

// Archive reads and writes everything one account owns, table by table.
// Import adds the tables in one transaction and refuses rows whose ids are
// taken.
type Archive interface {
	// Export passes every row the account has to row, a table at a time, then
	// its sharing records to sharing, all as they were at one moment.
	Export(ctx context.Context, owner kernel.OwnerID, row func(table string, r Row) error, sharing func(Row) error) error
	// ImportRows calls check, if set, under the owner's lock in the write transaction.
	ImportRows(ctx context.Context, owner kernel.OwnerID, check func(Repo) error, tables []Table) error
	// DeleteAccount removes every row of the account and the account itself,
	// at once, and returns the hashes of the files it held. In the same
	// transaction it checks that the account and the actor are still as
	// del expects (a Conflict when one changed, NotFound when it is gone)
	// and writes del.Log.
	DeleteAccount(ctx context.Context, del Deletion) ([]string, error)
}

// Deletion is one account deletion as the store carries it out.
type Deletion struct {
	// Bus numbers member decisions in a separate batch for each transaction attempt.
	Bus   *eventlog.Bus
	Owner kernel.OwnerID
	// Email and Role are the account as it was checked; the deletion is
	// refused if either changed meanwhile.
	Email, Role string
	// Actor deletes it; when it is another account, its role must still be
	// one of ActorRoles and it must not be suspended.
	Actor      kernel.OwnerID
	ActorRoles []string
	// Log is the admin log entry, written in the deletion's transaction.
	Log Action
}

// Blobs reads and writes file bytes for export and import, the one time
// bytes pass through the server.
type Blobs interface {
	ReadBlob(ctx context.Context, sha256 string) (io.ReadCloser, error)
	// WriteBlob stores bytes that must hash to sha256 and be size long.
	WriteBlob(ctx context.Context, sha256 string, size int64, r io.Reader) error
	// Stat reports whether the bytes are already stored and their size.
	Stat(ctx context.Context, sha256 string) (int64, bool, error)
}

// BlobSweeper protects an import's bytes against cleanup and removes bytes
// no owner holds any more.
type BlobSweeper interface {
	LockFiles(sha256s []string) func()
	// LockRoom keeps uploads of the account from taking room until its unlock.
	// Take it before a transaction.
	LockRoom(owner kernel.OwnerID) func()
	// Settled refuses files that a delete sent earlier may still take away.
	Settled(ctx context.Context, sha256s ...string) error
	// DropUnused deletes the bytes of each file nothing uses any more.
	DropUnused(ctx context.Context, sha256s []string) error
	// DropWritten is DropUnused for bytes a failed import wrote: a file
	// somebody is uploading stays too.
	DropWritten(ctx context.Context, sha256s []string) error
}

// Remover shows and takes down what a report was about (a copy on a share
// host); share hosts provide it. Nil until they do.
type Remover interface {
	// RemoveReported removes the reported copy, or closes the reported artifact
	// to everybody but its owner, in repo's transaction, the one
	// that closes the report. A copy already gone counts as removed.
	RemoveReported(ctx context.Context, repo Repo, r Report, batch *eventlog.Batch) error
	// ReportedNow is the reported copy's text as it is now, made as the
	// report's snapshot was, and when its sender last updated it. A NotFound
	// error if the copy is gone.
	ReportedNow(ctx context.Context, r Report) (text string, updated time.Time, err error)
	// OfArtifact reports whether r is about an artifact that is shared, not
	// about a copy or a page.
	OfArtifact(r Report) bool
}
