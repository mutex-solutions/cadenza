package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Repo is the storage sharing needs. Get* methods return a kernel NotFound
// error when nothing matches.
type Repo interface {
	// LockOwner serializes count-then-insert limits for one account in this
	// transaction (Postgres advisory lock; a no-op on SQLite).
	LockOwner(ctx context.Context, owner kernel.OwnerID) error
	// CheckAccount refuses a deleted or suspended account after LockOwner.
	CheckAccount(ctx context.Context, owner kernel.OwnerID) error
	HostRepo
	CopyRepo
	DoorRepo
	CopyPurgeRepo
	PeopleRepo
	OriginalsRepo
	MentionRepo
	AttachedRepo
	ShareLinkRepo
	// SubjectLive takes the request lock of the machine (or the session's
	// machine) and reports whether it is still there. Removing a machine takes
	// the same lock and closes its requests, so one opened under it never
	// outlives the machine. It comes before HoldArtifact in a transaction.
	SubjectLive(ctx context.Context, owner kernel.OwnerID, scope, id string) (bool, error)
	CreatePublishRequest(ctx context.Context, r *sharingdomain.PublishRequest) error
	GetPublishRequest(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.PublishRequest, error)
	UpdatePublishRequest(ctx context.Context, r *sharingdomain.PublishRequest) error
	// ClaimPublishRequest moves an open request to publishing version, the
	// one the owner allowed; false if it was answered or claimed first.
	ClaimPublishRequest(ctx context.Context, owner kernel.OwnerID, id string, at time.Time, version int) (bool, error)
	// FinishPublishRequest stores the answer of a claimed request, and the
	// version that went out.
	FinishPublishRequest(ctx context.Context, r *sharingdomain.PublishRequest) error
	// ReleasePublishRequest returns a claimed request to open for a
	// retry, or closes it when its machine or artifact is gone. The caller
	// holds the locks of both.
	ReleasePublishRequest(ctx context.Context, owner kernel.OwnerID, id string) error
	// ReopenPublishRequest takes back a no; false if the request is not
	// denied any more or the machine that asked was removed.
	ReopenPublishRequest(ctx context.Context, owner kernel.OwnerID, id string) (bool, error)
	// SetPublishRequestReason changes an open request's reason; false if it
	// was answered first.
	SetPublishRequestReason(ctx context.Context, owner kernel.OwnerID, id, reason string) (bool, error)
	// ExpirePublishRequest closes an open request unanswered; false if it
	// was answered first.
	ExpirePublishRequest(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error)
	ListOpenPublishRequests(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.PublishRequest, error)
	// ListArtifactPublishRequests lists every request about one artifact,
	// answered ones too, newest first.
	ListArtifactPublishRequests(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]sharingdomain.PublishRequest, error)
	AppendEvent(ctx context.Context, e *eventlogdomain.Event) error
	// AppendEventForAll is eventlog.Appender's.
	AppendEventForAll(ctx context.Context, e, member eventlogdomain.Event) ([]eventlogdomain.Event, error)
}

// HostRepo stores share hosts (this server's side) and host keys (the
// host's side).
type HostRepo interface {
	CreateShareHost(ctx context.Context, h *sharingdomain.Host) error
	GetShareHost(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.Host, error)
	UpdateShareHost(ctx context.Context, h *sharingdomain.Host) error
	// ReplaceShareHost stores h in the place of the host with the id old. The
	// copies sent there and the answered requests name h from then on, but not a
	// no to a session, which Undo could reopen.
	ReplaceShareHost(ctx context.Context, old string, h *sharingdomain.Host) error
	// ListRefusedOnHost lists the requests for the host the owner said no to,
	// the newest no first.
	ListRefusedOnHost(ctx context.Context, owner kernel.OwnerID, hostID string) ([]sharingdomain.PublishRequest, error)
	DeleteShareHost(ctx context.Context, owner kernel.OwnerID, id string) error
	ListShareHosts(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Host, error)
	// GetSetting and SetSetting keep that an account removed this server
	// from its sources.
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
	// ClearPublishNotice records that the owner was told what agents may publish.
	ClearPublishNotice(ctx context.Context, owner kernel.OwnerID) error

	CreateHostKey(ctx context.Context, k *sharingdomain.HostKey) error
	// HostKeyByHash finds a key by the hash of its secret, of any owner.
	HostKeyByHash(ctx context.Context, hash string) (*sharingdomain.HostKey, error)
	ListHostKeys(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.HostKey, error)
	DeleteHostKey(ctx context.Context, owner kernel.OwnerID, id string) error
	// RenameHostKey changes one key's label; NotFound when the owner has no such key.
	RenameHostKey(ctx context.Context, owner kernel.OwnerID, id, label string) error
	TouchHostKey(ctx context.Context, id string, at time.Time) error
}

// CopyRepo stores copies sent out (Sent), copies held here (Copy) and who
// they were sent to (Recipient).
type CopyRepo interface {
	// HoldArtifact keeps the original from being deleted until the
	// transaction ends; a NotFound error if it is gone.
	HoldArtifact(ctx context.Context, owner kernel.OwnerID, id string) error
	// HoldPublished is HoldArtifact, and whether agents may still see the
	// original: Unpublish takes the same lock, so whatever opens a page for them
	// comes before it, and is found, or after it, and is refused.
	HoldPublished(ctx context.Context, owner kernel.OwnerID, id string) (bool, error)
	CreateSent(ctx context.Context, s *sharingdomain.Sent) error
	GetSent(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.Sent, error)
	// SendTookUp records that the send whose copy would have got the id sendID
	// finished the copy sentID, which an earlier send had left unconfirmed.
	SendTookUp(ctx context.Context, owner kernel.OwnerID, sendID, sentID string) error
	// SentBySend is the copy with the id sendID, or the one that send finished.
	SentBySend(ctx context.Context, owner kernel.OwnerID, sendID string) (*sharingdomain.Sent, error)
	// UpdateSent updates the version-related columns of a sent copy; it never
	// changes sync, which SetSentSync owns. A NotFound error if the copy was
	// removed since it was read: removal is final.
	UpdateSent(ctx context.Context, s *sharingdomain.Sent) error
	// FinishSent records where a copy lives on its source, once the source
	// answered; a copy removed meanwhile is "not found".
	FinishSent(ctx context.Context, s *sharingdomain.Sent) error
	// SetSentPage stores what the owner set on a public page (its name, end and
	// switch) and its address; a page removed meanwhile is "not found".
	SetSentPage(ctx context.Context, s *sharingdomain.Sent) error
	// DropUnfinishedSent forgets a copy its source refused.
	DropUnfinishedSent(ctx context.Context, owner kernel.OwnerID, id string) error
	// SetSentTakenDown records what the source said: an admin took the copy down, or not.
	SetSentTakenDown(ctx context.Context, owner kernel.OwnerID, id string, down bool) error
	// RemoveSent marks a sent copy removed; the first removal's time stays.
	RemoveSent(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error
	// SetSentSync changes only the copy's sync setting and update time, as
	// the owner's own choice (SyncSet).
	SetSentSync(ctx context.Context, owner kernel.OwnerID, id, sync string, at time.Time) error
	// SyncAgentLink turns Keep up to date on for a link an agent made; false
	// if the owner chose its setting or removed it, or it is paused.
	SyncAgentLink(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error)
	// PauseSync turns Keep up to date off for every copy of the artifact that is
	// not removed, until SetSentSync: use pauseSync, which also tells the owner.
	PauseSync(ctx context.Context, owner kernel.OwnerID, artifactID string) error
	// ListAgentLinks lists every public link agents made that is still
	// there, newest first.
	ListAgentLinks(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Sent, error)
	// CountAgentLinksSince counts the public links the agents of one
	// computer made since a time, removed ones too.
	CountAgentLinksSince(ctx context.Context, owner kernel.OwnerID, machineID string, since time.Time) (int, error)
	// ListSent lists the copies of one artifact an owner sent out, newest
	// first, removed ones too.
	ListSent(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]sharingdomain.Sent, error)
	// ListActiveSent lists every copy an owner sent out that is not removed,
	// newest first: of one artifact, or all with "".
	ListActiveSent(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]sharingdomain.Sent, error)
	// ListSentTo lists the copies an owner sent to one person here.
	ListSentTo(ctx context.Context, owner, recipient kernel.OwnerID) ([]sharingdomain.Sent, error)
	// ListSyncLanes lists the accounts and hosts that have copies for ListAutoSync.
	ListSyncLanes(ctx context.Context) ([]SyncLane, error)
	// ListAutoSync lists a lane's copies kept in sync, not removed and behind
	// their original, after the (updated_at, id) cursor, oldest first.
	ListAutoSync(ctx context.Context, lane SyncLane, afterUpdatedAt time.Time, afterID string, limit int) ([]sharingdomain.Sent, error)
	// CountSendsSince counts each address reached and page published since a time.
	CountSendsSince(ctx context.Context, owner kernel.OwnerID, since time.Time) (SendCounts, error)

	CreateCopy(ctx context.Context, c *Copy) error
	// KeepFiles holds the owner's records of the files until the transaction
	// ends, so no purge forgets them before the copy shows, and returns the
	// files the owner has no record of.
	KeepFiles(ctx context.Context, owner kernel.OwnerID, sha256s []string) (missing []string, err error)
	GetCopy(ctx context.Context, id string) (*Copy, error)
	GetCopyBySlug(ctx context.Context, slug string) (*Copy, error)
	// UpdateCopy replaces what a copy holds; a NotFound error if it was
	// removed since it was read: removal is final.
	UpdateCopy(ctx context.Context, c *Copy) error
	// SetCopyPage stores the end, the switch and the slug of a public page; a
	// NotFound error if it was removed since it was read.
	SetCopyPage(ctx context.Context, c *Copy) error
	// RemoveCopy marks a copy removed; the first removal's time stays.
	RemoveCopy(ctx context.Context, id string, at time.Time) error

	CreateRecipient(ctx context.Context, r *sharingdomain.Recipient) error
	GetRecipient(ctx context.Context, copyID string, person kernel.OwnerID) (*sharingdomain.Recipient, error)
	UpdateRecipient(ctx context.Context, r *sharingdomain.Recipient) error
	// SavePageReader records that from told rc.Person about the public page
	// rc.CopyID. Told again, the time of the first stays.
	SavePageReader(ctx context.Context, from kernel.OwnerID, rc *sharingdomain.Recipient) error
	// GetPageReader is where a public page stands for somebody who was told
	// about it; UpdateRecipient stores it too (Recipient.Page).
	GetPageReader(ctx context.Context, copyID string, person kernel.OwnerID) (*sharingdomain.Recipient, error)
	// GetOpenRecipient and GetOpenPageReader are the same for the person who
	// reads: a NotFound error while their account is suspended.
	GetOpenRecipient(ctx context.Context, copyID string, person kernel.OwnerID) (*sharingdomain.Recipient, error)
	GetOpenPageReader(ctx context.Context, copyID string, person kernel.OwnerID) (*sharingdomain.Recipient, error)
	// TellByHandle records when a reader of a page (SavePageReader) was first
	// told about it by handle; a later call changes nothing.
	TellByHandle(ctx context.Context, copyID string, person kernel.OwnerID, at time.Time) error
	// ListRecipients lists everyone here a copy reached, or who was told about a page.
	ListRecipients(ctx context.Context, copyID string) ([]sharingdomain.Recipient, error)
	// ListReached lists everyone here who has a copy owner sent or was told
	// about a page of theirs, removed ones left out.
	ListReached(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Recipient, error)
	// ReceivedCopies is ListReceived without public pages. A page is never
	// another copy of an original, even when the origins match.
	ReceivedCopies(ctx context.Context, person, sender kernel.OwnerID) ([]Received, error)
	// ListReceived lists every copy sender sent person that is not removed,
	// declined and blocked ones too, oldest first, then the pages sender told
	// them about, without their origin.
	ListReceived(ctx context.Context, person, sender kernel.OwnerID) ([]Received, error)
}

// RemovedCopy is a removed copy that still has content.
type RemovedCopy struct {
	ID        string
	Owner     kernel.OwnerID
	RemovedAt time.Time
}

// CopyPurgeRepo deletes what removed copies hold.
type CopyPurgeRepo interface {
	// RemovedCopies lists copies removed at or before before that still have
	// content, by removal time and id, after the copy after. It leaves out those
	// a report keeps: one that is open, or a takedown an admin can still undo.
	RemovedCopies(ctx context.Context, before time.Time, after RemovedCopy, limit int) ([]RemovedCopy, error)
	// CopyFiles are the files a copy holds: all that its content names.
	CopyFiles(ctx context.Context, id string) ([]string, error)
	// SearchContent looks for the files in every version and reply the owner
	// has. It reads a lot, so call it outside a transaction.
	SearchContent(ctx context.Context, owner kernel.OwnerID, sha256s []string) (library.ContentFiles, error)
	// PurgeCopy empties a removed copy and forgets those of its files nothing
	// else of the owner's uses, and returns them; their bytes are marked for
	// deletion in the same transaction. A Conflict means another change is
	// using one of the files right now.
	PurgeCopy(ctx context.Context, c RemovedCopy, sha256s []string, content library.ContentFiles) ([]string, error)
}

// Shared is a copy with where it stands for one recipient.
type Shared struct {
	Copy      Copy
	Recipient sharingdomain.Recipient
}

// SharedRow contains only the fields used by the recipient list. A whole
// copy includes the post, files, origin and link settings, even when empty.
type SharedRow struct {
	ID, Slug, Audience    string
	Owner                 kernel.OwnerID
	Title, Kind, State    string
	Version               int
	UpdatedAt, ReceivedAt time.Time
	Page                  sharingdomain.Page
	IsPage                bool
}

// SharedCursor is the last row of a page of ListShared.
type SharedCursor struct {
	ReceivedAt time.Time
	ID         string
}

// Received is where a copy stands for one recipient and what it is a copy
// of, without its content.
type Received struct {
	KeyID     string
	Origin    CopyOrigin
	Recipient sharingdomain.Recipient
}

// PeopleRepo stores profiles, contacts, blocks and invites.
type PeopleRepo interface {
	// Profiles returns one profile per requested account, defaulting like GetProfile.
	Profiles(ctx context.Context, ids []kernel.OwnerID) (map[kernel.OwnerID]sharingdomain.Profile, error)
	// HandlesFor returns one handle per requested account, as viewer knows it
	// (see Blockers), "" for who has none.
	HandlesFor(ctx context.Context, viewer kernel.OwnerID, ids []kernel.OwnerID) (map[kernel.OwnerID]string, error)
	// GetProfile returns the owner's profile, or DefaultProfile when unset.
	GetProfile(ctx context.Context, owner kernel.OwnerID) (sharingdomain.Profile, error)
	// SaveProfile stores p; a Conflict error if another account has its handle.
	SaveProfile(ctx context.Context, p sharingdomain.Profile) error
	ProfileByHandle(ctx context.Context, handle string) (sharingdomain.Profile, error)

	// LockHandles lets one transaction at a time change who has which handle.
	// Take it after everything else a transaction changes: deleting an account
	// does too, so the two can't wait for each other.
	LockHandles(ctx context.Context) error
	// HasAccount reports whether owner's account is still there.
	HasAccount(ctx context.Context, owner kernel.OwnerID) (bool, error)
	// GetAccountByEmail finds an account by its confirmed address, and
	// InviteStopped whether an address is on the list of stopped ones.
	GetAccountByEmail(ctx context.Context, email string) (*account.Account, error)
	account.StopReader
	// HandleInUse reports whether another account than except has handle,
	// live or kept, or one that looks like it.
	HandleInUse(ctx context.Context, handle string, except kernel.OwnerID) (bool, error)
	// OldHandles are the handles owner had, the last first.
	OldHandles(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.OldHandle, error)
	// OldHandlesLike are everyone's old handles that are handle or look like
	// it. One of a deleted account has no owner and no text.
	OldHandlesLike(ctx context.Context, handle string) ([]sharingdomain.OldHandle, error)
	AddOldHandle(ctx context.Context, o sharingdomain.OldHandle) error
	// DropOldHandle forgets that owner gave handle up.
	DropOldHandle(ctx context.Context, owner kernel.OwnerID, handle string) error
	PurgeOldHandles(ctx context.Context, now time.Time) error
	// KnownPeople are the people with a live handle whom viewer knows: those
	// they always accept from, sent to by handle or accepted something from.
	KnownPeople(ctx context.Context, viewer kernel.OwnerID) ([]sharingdomain.Profile, error)
	// KnownOldHandles are the handles those people changed for another, the
	// last first.
	KnownOldHandles(ctx context.Context, viewer kernel.OwnerID) ([]sharingdomain.OldHandle, error)
	// Blockers are the people who blocked viewer, each as viewer knew them.
	Blockers(ctx context.Context, viewer kernel.OwnerID) (map[kernel.OwnerID]sharingdomain.Blocker, error)
	// FindPeople lists at most limit people with a live handle after a handle,
	// by handle: all who have the words as viewer knows them, and maybe others.
	FindPeople(ctx context.Context, viewer kernel.OwnerID, words []string, after string, limit int) ([]sharingdomain.Profile, error)

	AddContact(ctx context.Context, owner, person kernel.OwnerID, at time.Time) error // already one: nothing changes
	RemoveContact(ctx context.Context, owner, person kernel.OwnerID) error
	// Standing is what owner and person decided about each other.
	Standing(ctx context.Context, owner, person kernel.OwnerID) (Standing, error)
	ListContacts(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Profile, error)

	// AddBlock keeps with the block how owner is known at that moment. Already
	// blocked: nothing changes.
	AddBlock(ctx context.Context, owner, person kernel.OwnerID, at time.Time) error
	RemoveBlock(ctx context.Context, owner, person kernel.OwnerID) error
	IsBlocked(ctx context.Context, owner, person kernel.OwnerID) (bool, error)
	ListBlocked(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Profile, error)

	CreateShareInvite(ctx context.Context, i *sharingdomain.Invite) error
	ShareInviteByHash(ctx context.Context, hash string) (*sharingdomain.Invite, error)
	UpdateShareInvite(ctx context.Context, i *sharingdomain.Invite) error
	// CountShareInvitesSince counts the email addresses sender gave something
	// to since a time, whether or not they have an account.
	CountShareInvitesSince(ctx context.Context, sender kernel.OwnerID, since time.Time) (int, error)
	// OpenShareInviteTo reports whether an address has an unclaimed, unexpired invite.
	OpenShareInviteTo(ctx context.Context, email string, now time.Time) (bool, error)
	// ListOpenShareInvitesTo lists them, the oldest first, without those from
	// before v0.3.9, which are for whoever has the link.
	ListOpenShareInvitesTo(ctx context.Context, email string, now time.Time) ([]*sharingdomain.Invite, error)
	// OpenCopyInviteTo is OpenShareInviteTo for the invites to one copy.
	OpenCopyInviteTo(ctx context.Context, copyID, email string, now time.Time) (bool, error)
	// AskedCopyInvite reports whether the owner of copyID gave it to email
	// after a time, whether or not that made an invite.
	AskedCopyInvite(ctx context.Context, copyID, email string, after time.Time) (bool, error)
}
