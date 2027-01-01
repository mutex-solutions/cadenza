package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Store runs fn in one transaction. Repo methods on the Store itself run
// outside a transaction.
type Store interface {
	Repo
	InTx(ctx context.Context, fn func(Repo) error) error
	// InRead runs fn's reads on what is stored at one moment; fn can't write.
	InRead(ctx context.Context, fn func(Repo) error) error
	// ListShared lists the requests and accepted copies person sees, last
	// received first, from one sender or from anyone (""): one row for each
	// original, however many copies of it they were sent. Only the fields
	// for the list are loaded, not the copy body or its origin.
	ListShared(ctx context.Context, person, from kernel.OwnerID, after *SharedCursor, limit int) ([]SharedRow, error)
	// ListSharedPages is ListShared for the public pages person was told
	// about: each is a row of its own.
	ListSharedPages(ctx context.Context, person, from kernel.OwnerID, after *SharedCursor, limit int) ([]SharedRow, error)
	// ListSharedOriginals lists the artifacts person may open and those they
	// are invited to at now, last received first. What is closed to them for
	// any reason is left out.
	ListSharedOriginals(ctx context.Context, person, from kernel.OwnerID, now time.Time, limit int) ([]SharedOriginal, error)
}

// Publisher carries a transaction's events to the live bus in order.
type Publisher interface {
	Batch() *eventlog.Batch
}

// Artifacts reads the originals a copy freezes: the library's service.
type Artifacts interface {
	// Snapshot is one published version of one of the owner's artifacts;
	// version 0 is the latest.
	Snapshot(ctx context.Context, owner kernel.OwnerID, id string, version int) (library.Snapshot, error)
	// AgentSnapshot is the latest published version for an agent, through
	// the permission check (hidden or missing is "not found", listed but
	// unreadable is refused).
	AgentSnapshot(ctx context.Context, a library.Actor, id string) (library.Snapshot, error)
	// CheckRead is only that check. AgentSnapshot also keeps what the owner
	// wrote in a canvas as a version.
	CheckRead(ctx context.Context, a library.Actor, id string) error
	// LatestVersion is the artifact's latest published version.
	LatestVersion(ctx context.Context, owner kernel.OwnerID, id string) (int, error)
	// NoteState is the latest version, and for a canvas when it last changed.
	NoteState(ctx context.Context, owner kernel.OwnerID, id string) (library.NoteState, error)
	// DeleteUncopied deletes the artifact unless a copy of it is still out
	// there, and reports whether it did.
	DeleteUncopied(ctx context.Context, owner kernel.OwnerID, id string) (bool, error)
	// SetPublished takes one of the owner's own artifacts back from agents, or
	// lets them read it again.
	SetPublished(ctx context.Context, owner kernel.OwnerID, id string, on bool) error
	// Resolve is what an account may do with an artifact, its own or one
	// somebody shares with it; everything else is "not found".
	Resolve(ctx context.Context, c library.Caller, id, least string) (library.Reach, error)
}

// Files is what sharing needs from file storage: the files service.
type Files interface {
	CopyDownloads(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, needSize []int) ([]files.FileURL, error)
	ConfirmCopy(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (files.CopyReader, error)
	PrepareCopyUpload(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (files.UploadResponse, error)
	DownloadURL(ctx context.Context, owner kernel.OwnerID, sha256, name string) (files.FileURL, error)
	// DropUnused deletes the bytes of the files nothing uses any more. It
	// searches everything stored once per call, so call it for many files.
	DropUnused(ctx context.Context, sha256s []string) error
}

// Accounts is what sharing needs from the account context: who has an
// account here, reports for the admins (Block and report) and the
// "stop all invites" list, which account invites and share invites have in
// common.
type Accounts interface {
	Limits(kernel.OwnerID) kernel.AccountLimits
	Get(ctx context.Context, id kernel.OwnerID) (*account.Account, error)
	ByEmail(ctx context.Context, email string) (*account.Account, error)
	// Suspended reports whether an admin suspended the account; its host
	// keys stop and its public pages go offline at once.
	Suspended(id kernel.OwnerID) bool
	// Public reports whether this server is in Public mode, where its own
	// people can publish public links on it.
	Public() bool
	FileReport(ctx context.Context, in account.NewReport) (string, error)
	// CheckRoom refuses a report whose reason FileReport would have no room for.
	CheckRoom(ctx context.Context, in account.NewReport) error
	InvitesStopped(ctx context.Context, email string) (bool, error)
	// StopInvitesTo ends every open invite to an address, those of this context
	// too.
	StopInvitesTo(ctx context.Context, email string) error
}

// Conn is how this server reaches a share host.
type Conn struct {
	URL string
	Key string
	// localSender is the account telling people about a page here. It may
	// differ from the account that issued the key. Never sent to a host.
	localSender kernel.OwnerID
}

// FileSource is a file to copy to a host, with a signed link to its bytes here.
type FileSource struct {
	Ref media.FileRef
	URL string
}

// KeyRefused is the error of a host that no longer takes this server's key:
// the source disconnected this server.
type KeyRefused struct{ Err error }

func (e *KeyRefused) Error() string { return e.Err.Error() }
func (e *KeyRefused) Unwrap() error { return e.Err }

// Remote talks to share hosts over their API (incoming-*).
type Remote interface {
	// Upload stores the files the host doesn't have yet, and reports whether
	// the host keeps the ids of the copies it is sent (IncomingCopy.ID).
	Upload(ctx context.Context, c Conn, files []FileSource) (keepsIDs bool, err error)
	Create(ctx context.Context, c Conn, in IncomingCopy) (IncomingCopyOutput, error)
	Update(ctx context.Context, c Conn, id string, in IncomingCopy) (IncomingCopyOutput, error)
	Remove(ctx context.Context, c Conn, id string) error
}

// PageRemote is a Remote that also sets public pages and tells people about
// them. Can asks the host first: one from before v0.3.9 would make a page
// without its end and not say so.
type PageRemote interface {
	Can(ctx context.Context, c Conn) (ShareHostCan, error)
	SetPage(ctx context.Context, c Conn, id string, in IncomingCopySet) (IncomingCopyOutput, error)
	TellPage(ctx context.Context, c Conn, id string, in PageTellInput) (PageTold, error)
}

// LinkState is what a copy's link answers someone who is not signed in.
type LinkState int

// What a copy's link can answer.
const (
	LinkUnknown   LinkState = iota // it can't be told, for example when a proxy answered for the source
	LinkGone                       // the source says nothing is there
	LinkTakenDown                  // an admin took the page down after a report; it may be restored
	LinkHidden                     // the page's account is suspended; it comes back when that ends
	LinkShut                       // the page is switched off or ended; it may open again
	LinkUp                         // the source answered: no admin has the page down
)

// LinkChecker reads a copy's link the way anyone with it would. Only the
// source's own answer says a page is gone or taken down. copyID is the
// copy's id on its source, which only its sender knows: the source tells
// who names it that a page is hidden, not gone.
type LinkChecker interface {
	CheckLink(ctx context.Context, link, copyID string) (LinkState, error)
}

// Connector is what connecting to a Public source by code needs from the
// network: the source's API address and its two connection calls.
type Connector interface {
	// ResolveAPI turns a source's web address into its API address.
	ResolveAPI(ctx context.Context, webURL string) (string, error)
	RequestConnection(ctx context.Context, apiURL, name string) (ConnectionRequestOutput, error)
	PollConnection(ctx context.Context, apiURL, id, secret string) (ConnectionPollOutput, error)
}

// NameReader asks a source how the owner of the key appears there. A source
// from before handles were kept answers NotFound.
type NameReader interface {
	SourceHandle(ctx context.Context, c Conn) (SourceHandle, error)
}

// Renderer turns Markdown into safe HTML. A copy's summary is rendered
// here, never taken as HTML from the server that sent it.
type Renderer interface {
	Render(md string) string
}

// Mailer sends email: invites, and that something was shared.
type Mailer interface {
	Send(ctx context.Context, m account.Mail) error
	// Enabled is false while no email can go out.
	Enabled() bool
}
