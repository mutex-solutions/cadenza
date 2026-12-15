package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Repo is the storage sharing needs. Get* methods return a kernel NotFound
// error when nothing matches.
type Repo interface {
	HostRepo
	CopyRepo
	PeopleRepo
	CreatePublishRequest(ctx context.Context, r *PublishRequest) error
	GetPublishRequest(ctx context.Context, owner kernel.OwnerID, id string) (*PublishRequest, error)
	UpdatePublishRequest(ctx context.Context, r *PublishRequest) error
	ListOpenPublishRequests(ctx context.Context, owner kernel.OwnerID) ([]PublishRequest, error)
	AppendEvent(ctx context.Context, e *eventlog.Event) error
}

// HostRepo stores share hosts (this server's side) and host keys (the
// host's side).
type HostRepo interface {
	CreateShareHost(ctx context.Context, h *Host) error
	GetShareHost(ctx context.Context, owner kernel.OwnerID, id string) (*Host, error)
	UpdateShareHost(ctx context.Context, h *Host) error
	DeleteShareHost(ctx context.Context, owner kernel.OwnerID, id string) error
	ListShareHosts(ctx context.Context, owner kernel.OwnerID) ([]Host, error)

	CreateHostKey(ctx context.Context, k *HostKey) error
	// HostKeyByHash finds a key by the hash of its secret, of any owner.
	HostKeyByHash(ctx context.Context, hash string) (*HostKey, error)
	ListHostKeys(ctx context.Context, owner kernel.OwnerID) ([]HostKey, error)
	DeleteHostKey(ctx context.Context, owner kernel.OwnerID, id string) error
	TouchHostKey(ctx context.Context, id string, at time.Time) error
}

// CopyRepo stores copies sent out (Sent), copies held here (Copy) and who
// they were sent to (Recipient).
type CopyRepo interface {
	CreateSent(ctx context.Context, s *Sent) error
	GetSent(ctx context.Context, owner kernel.OwnerID, id string) (*Sent, error)
	UpdateSent(ctx context.Context, s *Sent) error
	// ListSent lists an owner's copies sent out, newest first: of one
	// artifact, or all with "".
	ListSent(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]Sent, error)
	// ListSentTo lists the copies an owner sent to one person here.
	ListSentTo(ctx context.Context, owner, recipient kernel.OwnerID) ([]Sent, error)
	// ListAutoSync lists every owner's copies kept in sync and not removed.
	ListAutoSync(ctx context.Context, limit int) ([]Sent, error)
	// CountPersonCopiesSince counts the copies an owner sent to people here since a time.
	CountPersonCopiesSince(ctx context.Context, owner kernel.OwnerID, since time.Time) (int, error)

	CreateCopy(ctx context.Context, c *Copy) error
	GetCopy(ctx context.Context, id string) (*Copy, error)
	GetCopyBySlug(ctx context.Context, slug string) (*Copy, error)
	UpdateCopy(ctx context.Context, c *Copy) error

	CreateRecipient(ctx context.Context, r *Recipient) error
	GetRecipient(ctx context.Context, copyID string, person kernel.OwnerID) (*Recipient, error)
	UpdateRecipient(ctx context.Context, r *Recipient) error
	// ListShared lists the copies sent to person that are not removed,
	// newest first, from one sender or from anyone ("").
	ListShared(ctx context.Context, person, from kernel.OwnerID) ([]Shared, error)
}

// Shared is a copy with where it stands for one recipient.
type Shared struct {
	Copy      Copy
	Recipient Recipient
}

// PeopleRepo stores profiles, contacts, blocks, reports and invites.
type PeopleRepo interface {
	// GetProfile returns the owner's profile, or DefaultProfile when unset.
	GetProfile(ctx context.Context, owner kernel.OwnerID) (Profile, error)
	// SaveProfile stores p; a Conflict error if another account has its handle.
	SaveProfile(ctx context.Context, p Profile) error
	ProfileByHandle(ctx context.Context, handle string) (Profile, error)
	ProfileByEmail(ctx context.Context, email string) (Profile, error)

	AddContact(ctx context.Context, owner, person kernel.OwnerID, at time.Time) error // already one: nothing changes
	RemoveContact(ctx context.Context, owner, person kernel.OwnerID) error
	IsContact(ctx context.Context, owner, person kernel.OwnerID) (bool, error)
	ListContacts(ctx context.Context, owner kernel.OwnerID) ([]Profile, error)

	AddBlock(ctx context.Context, owner, person kernel.OwnerID, at time.Time) error // already blocked: nothing changes
	RemoveBlock(ctx context.Context, owner, person kernel.OwnerID) error
	IsBlocked(ctx context.Context, owner, person kernel.OwnerID) (bool, error)
	ListBlocked(ctx context.Context, owner kernel.OwnerID) ([]Profile, error)
	CreateShareReport(ctx context.Context, r *Report) error

	CreateInvite(ctx context.Context, i *Invite) error
	InviteByHash(ctx context.Context, hash string) (*Invite, error)
	UpdateInvite(ctx context.Context, i *Invite) error
	CountInvitesSince(ctx context.Context, sender kernel.OwnerID, since time.Time) (int, error)
	// OpenInviteFor reports whether copyID has an unclaimed, unexpired invite.
	OpenInviteFor(ctx context.Context, copyID string, now time.Time) (bool, error)
	StopInvites(ctx context.Context, email string, at time.Time) error // already stopped: nothing changes
	InvitesStopped(ctx context.Context, email string) (bool, error)
}

// Report is a block and report: the server's admins are told, with a
// snapshot of what was sent (R61, R66).
type Report struct {
	ID        string
	Reporter  kernel.OwnerID
	Person    kernel.OwnerID
	CopyID    string
	Snapshot  spec.CopyContent
	CreatedAt time.Time
}

// Store runs fn in one transaction. Repo methods on the Store itself run
// outside a transaction.
type Store interface {
	Repo
	InTx(ctx context.Context, fn func(Repo) error) error
}

// Publisher carries a transaction's events to the live bus in order.
type Publisher interface {
	Batch() *eventlog.Batch
}

// Artifacts reads the originals a copy freezes: the library's service.
type Artifacts interface {
	// Snapshot is the latest published version of one of the owner's artifacts.
	Snapshot(ctx context.Context, owner kernel.OwnerID, id string) (library.Snapshot, error)
	// AgentSnapshot is Snapshot for an agent, through the permission check
	// (hidden or missing is "not found", listed but unreadable is refused).
	AgentSnapshot(ctx context.Context, a library.Actor, id string) (library.Snapshot, error)
	// LatestVersion is the artifact's latest published version.
	LatestVersion(ctx context.Context, owner kernel.OwnerID, id string) (int, error)
}

// Files is what sharing needs from file storage: the files service.
type Files interface {
	PrepareUpload(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (spec.UploadResponse, error)
	Confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error
	DownloadURL(ctx context.Context, owner kernel.OwnerID, sha256 string) (spec.FileURL, error)
}

// Conn is how this server reaches a share host.
type Conn struct {
	URL string
	Key string
}

// FileSource is a file to copy to a host, with a signed link to its bytes here.
type FileSource struct {
	Ref media.FileRef
	URL string
}

// Remote talks to share hosts over their API (incoming-*).
type Remote interface {
	// Upload stores the files the host doesn't have yet.
	Upload(ctx context.Context, c Conn, files []FileSource) error
	Create(ctx context.Context, c Conn, in spec.IncomingCopy) (spec.IncomingCopyOutput, error)
	Update(ctx context.Context, c Conn, id string, in spec.IncomingCopy) (spec.IncomingCopyOutput, error)
	Remove(ctx context.Context, c Conn, id string) error
}

// Renderer turns Markdown into safe HTML. A copy's summary is rendered
// here, never taken as HTML from the server that sent it.
type Renderer interface {
	Render(md string) string
}

// Mail is one email.
type Mail struct {
	To      string
	Subject string
	Text    string
}

// Mailer sends email (invites).
type Mailer interface {
	Send(ctx context.Context, m Mail) error
}
