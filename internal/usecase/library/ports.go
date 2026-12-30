package library

import (
	"context"
	"encoding/json"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"io"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// ImportSettings reads and updates the history of opened files under the owner's lock.
type ImportSettings interface {
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}

// Repo is the storage the library needs. Get* methods return a kernel NotFound
// error when nothing matches.
type Repo interface {
	catalogdomain.BlockReader
	MentionWriter
	// LockOwner serialises count-then-insert limits for one account in this
	// transaction (Postgres advisory lock; a no-op on SQLite).
	LockOwner(ctx context.Context, owner kernel.OwnerID) error
	// CheckAccount refuses an account that was deleted or suspended, for a
	// change that stores something for it, in the change's transaction.
	CheckAccount(ctx context.Context, owner kernel.OwnerID) error
	ImportSettings
	CreateThread(ctx context.Context, t *Thread) error
	// AddThread is CreateThread for a change by the account itself: it refuses
	// an account that was deleted or suspended since the request came in, as
	// CheckAccount does. The caller holds the account's lock.
	AddThread(ctx context.Context, t *Thread) error
	GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*Thread, error)
	// GetThreadForUpdate is GetThread holding the thread's row lock until
	// the transaction ends: a change read through it and written back can't
	// undo, or be undone by, another change made meanwhile (Postgres runs
	// transactions side by side; SQLite one at a time).
	GetThreadForUpdate(ctx context.Context, owner kernel.OwnerID, id string) (*Thread, error)
	UpdateThread(ctx context.Context, t *Thread) error
	// CountThreads is how many artifacts the owner has, for the quota.
	CountThreads(ctx context.Context, owner kernel.OwnerID) (int64, error)
	// CountThreadsAndDrafts adds the drafts that have no canvas yet, both
	// counted at one moment.
	CountThreadsAndDrafts(ctx context.Context, owner kernel.OwnerID) (int64, error)
	// LatestOpenThread is the session's most recently updated open thread.
	LatestOpenThread(ctx context.Context, owner kernel.OwnerID, sessionID string) (*Thread, error)
	GetThreadRow(ctx context.Context, owner kernel.OwnerID, id string) (*ThreadRow, error)
	// ListThreads lists threads, newest change first; archived ones are
	// included only when asked.
	ListThreads(ctx context.Context, owner kernel.OwnerID, includeArchived bool, limit int) ([]ThreadRow, error)
	// AgentList lists the artifacts v may know exist, archived too, newest
	// change first. Those hidden from v are never read, so neither the list
	// nor its time says there are any.
	AgentList(ctx context.Context, v permissiondomain.Viewer, limit int) ([]ThreadRow, error)
	// Continuable lists the open artifacts v's session may add versions to,
	// newest change first: the latest limit it made, and those the owner lets
	// it edit.
	Continuable(ctx context.Context, v permissiondomain.Viewer, limit int) ([]ThreadRow, error)

	AddDrawingPictures(ctx context.Context, p *Post) error
	MarkCatalogUsed(ctx context.Context, owner kernel.OwnerID, kind, name string, at time.Time) error
	CreatePost(ctx context.Context, p *Post) error // with its attachments
	// SetPostHTML stores a post's SummaryHTML, made again from its text.
	SetPostHTML(ctx context.Context, p *Post) error
	// GetPostByRetry prefers retryID, then earlier IDs in the order given.
	GetPostByRetry(ctx context.Context, owner kernel.OwnerID, sessionID, retryID string, prior ...string) (*Post, error)
	GetPost(ctx context.Context, owner kernel.OwnerID, id string) (*Post, error)
	ListPosts(ctx context.Context, owner kernel.OwnerID, threadID string) ([]Post, error)
	// LatestPost is the last of ListPosts.
	LatestPost(ctx context.Context, owner kernel.OwnerID, threadID string) (*Post, error)

	CreateQuestion(ctx context.Context, q *Question) error
	GetQuestion(ctx context.Context, owner kernel.OwnerID, id string) (*Question, error)
	// QuestionSessions maps the owner's known question ids to the sessions that asked.
	QuestionSessions(ctx context.Context, owner kernel.OwnerID, ids []string) (map[string]string, error)
	GetQuestionByRetry(ctx context.Context, owner kernel.OwnerID, sessionID, retryID string) (*Question, error)
	// CountOpenQuestions is how many questions of one session wait for the owner.
	CountOpenQuestions(ctx context.Context, owner kernel.OwnerID, sessionID string) (int, error)
	// UpdateQuestion writes the question's status and Waiting as given; the caller holds
	// the thread's row lock and read the question under it.
	UpdateQuestion(ctx context.Context, q *Question) error
	// CloseQuestion closes a question (answered, dismissed or replaced) only
	// while it is still open, returning a conflict when another writer closed
	// it first.
	CloseQuestion(ctx context.Context, q *Question) error
	ListQuestions(ctx context.Context, owner kernel.OwnerID, threadID string) ([]Question, error)
	// ListPostQuestions lists the questions about one version: those sent
	// with it first, in the agent's order, then the ones asked later.
	ListPostQuestions(ctx context.Context, owner kernel.OwnerID, postID string) ([]Question, error)
	// CreateAnswerReceipt records a send; a conflict when its author used
	// the id before. Author "" is the owner.
	CreateAnswerReceipt(ctx context.Context, x *AnswerReceipt) error
	GetAnswerReceipt(ctx context.Context, owner, author kernel.OwnerID, sendID string) (*AnswerReceipt, error)
	// OpenQuestionsBefore lists the questions still open on the posts of a
	// thread numbered below seq, reviews left out, in ListQuestions' order.
	OpenQuestionsBefore(ctx context.Context, owner kernel.OwnerID, threadID string, seq int) ([]Question, error)
	// ListOpenReviews lists the open review questions of one thread.
	ListOpenReviews(ctx context.Context, owner kernel.OwnerID, threadID string) ([]Question, error)

	CreateReply(ctx context.Context, r *Reply) error
	GetReply(ctx context.Context, owner kernel.OwnerID, id string) (*Reply, error)
	// SetAgentReply stores the agent's answer to a reply and nothing else of
	// it; a NotFound error if the reply is gone.
	SetAgentReply(ctx context.Context, owner kernel.OwnerID, id, text string, at time.Time) error
	ListReplies(ctx context.Context, owner kernel.OwnerID, threadID string) ([]Reply, error)
	// SendSpeaker is the id of the reply that stands for the send rep came
	// with: its verdict, else its first answer, else its first reply.
	SendSpeaker(ctx context.Context, rep *Reply) (string, error)
	// ThreadSessions names the agent sessions that asked in a thread or that
	// its replies are for; one that is gone is left out.
	ThreadSessions(ctx context.Context, owner kernel.OwnerID, threadID string) ([]SessionName, error)
	// AnswerFor is the answer reply to a question.
	AnswerFor(ctx context.Context, owner kernel.OwnerID, questionID string) (*Reply, error)
	// WaitedAnswer is AnswerFor with what a wait asks about it, in one read.
	WaitedAnswer(ctx context.Context, owner kernel.OwnerID, questionID string, usedSince time.Time) (*WaitedAnswer, error)
	// AnswerBefore is the answer rep, itself an answer, corrects: the one
	// sent before it to the same question.
	AnswerBefore(ctx context.Context, rep *Reply) (*Reply, error)
	// StatusChangesBetween counts the thread's status changes between two of
	// its replies, the later one's own included; 0 when the event log no
	// longer reaches back to them.
	StatusChangesBetween(ctx context.Context, earlier, later *Reply) (int, error)
	// Undelivered lists the session's replies with Seq > after, oldest first.
	Undelivered(ctx context.Context, owner kernel.OwnerID, sessionID string, after int64, limit int) ([]Reply, error)
	// MarkDelivered sets DeliveredAt on the session's replies with Seq <= upTo.
	MarkDelivered(ctx context.Context, owner kernel.OwnerID, sessionID string, upTo int64, at time.Time) (int, error)
	// VersionsSeen is what the session knows of the thread's versions
	// without saying so.
	VersionsSeen(ctx context.Context, owner kernel.OwnerID, threadID, sessionID string) (VersionsSeen, error)
	// SessionPolicy is what decides the reads and edits of one session for
	// one artifact; nil, which allows nothing, when the session is revoked,
	// its machine removed, or it was not used after usedSince.
	SessionPolicy(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, usedSince time.Time) (*permissiondomain.Policy, error)
	// SessionPolicies is SessionPolicy for many artifacts, in as many reads.
	SessionPolicies(ctx context.Context, owner kernel.OwnerID, sessionID string, artifactIDs []string, usedSince time.Time) (*permissiondomain.Policy, error)
	// SessionLiveSince is whether SessionPolicy would give a policy at all: all
	// that matters for the session that made an artifact.
	SessionLiveSince(ctx context.Context, owner kernel.OwnerID, sessionID string, usedSince time.Time) (bool, error)
	// MadeBy says which of the artifacts ids the session made itself (an
	// agent's work it holds, not the owner's canvas) and, when it made any,
	// whether it is live as for SessionLiveSince, in one read.
	MadeBy(ctx context.Context, owner kernel.OwnerID, sessionID string, ids []string, usedSince time.Time) (made map[string]bool, live bool, err error)
	// MadeDeleted is MadeBy for one artifact that is deleted and can still be
	// brought back; false for any other.
	MadeDeleted(ctx context.Context, owner kernel.OwnerID, sessionID, id string) (bool, error)
	// UnseenDeleted reports whether an artifact that is deleted and can still be
	// brought back was hidden from the session: another made it, and the owner
	// allowed neither this session nor its machine.
	UnseenDeleted(ctx context.Context, a Actor, id string) (bool, error)
	// PickedUp lists the latest limit replies in an artifact that their agent
	// picked up, or of those before the reply with the id before (NotFound
	// when that is none of them), oldest first, in one read.
	PickedUp(ctx context.Context, owner kernel.OwnerID, threadID, before string, limit int) ([]PickedUp, error)
	// LeftUnread is what an empty inbox looks through, in one read: the
	// latest sessions of a's agent on its computer with the replies nobody
	// picked up for them in artifacts that are not archived.
	LeftUnread(ctx context.Context, a Actor, sessions int) (LeftUnread, error)
	// TakeBackReply deletes a reply the agent has not picked up; false if
	// it has (or the reply is gone).
	TakeBackReply(ctx context.Context, owner kernel.OwnerID, id string) (bool, error)
	// MarkReplyDelivered marks one reply picked up; false if it already was,
	// or was taken back.
	MarkReplyDelivered(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error)

	// RecordRead remembers that the session knows v (it opened it or was
	// told of it); a lower version than the one stored changes nothing.
	RecordRead(ctx context.Context, owner kernel.OwnerID, sessionID string, v ReadVersion, at time.Time) error
	// InboxState is the session's acknowledged cursor (0 when unset) and
	// whether ArtifactUpdates has anything, in one read: the inbox's first.
	InboxState(ctx context.Context, v permissiondomain.Viewer) (cursor int64, updates bool, err error)
	// ArtifactUpdates lists the artifacts v's session read that have a newer
	// version since, newest change first: only those it can still read, and
	// not its own work.
	ArtifactUpdates(ctx context.Context, v permissiondomain.Viewer, limit int) ([]UpdateRow, error)

	// KeepFiles holds the owner's records of the files until the transaction
	// ends, so no purge forgets them before the use being stored shows, and
	// returns the files the owner has no record of. Call it right before
	// storing the use.
	KeepFiles(ctx context.Context, owner kernel.OwnerID, sha256s []string) (missing []string, err error)
	// Recorder writes the records of files the change uses for the first time.
	files.Recorder
	// FileThreads lists the threads a stored file belongs to that v may know
	// exist (with what the permission check needs of each), by id: at most
	// limit of them after the thread id after ("" for the first page).
	FileThreads(ctx context.Context, v permissiondomain.Viewer, sha256, after string, limit int) ([]Thread, error)
	// SentToOthers excludes a file or preview when no version shows it
	// and no current reply sends it to this session.
	SentToOthers(ctx context.Context, owner kernel.OwnerID, f FileFor) (bool, error)

	GetCursor(ctx context.Context, sessionID string) (int64, error) // 0 when unset
	SetCursor(ctx context.Context, sessionID string, seq int64) error

	AppendEvent(ctx context.Context, e *eventlogdomain.Event) error
	// AppendEventForAll is eventlog.Appender's.
	AppendEventForAll(ctx context.Context, e, member eventlogdomain.Event) ([]eventlogdomain.Event, error)

	Stars
	Drafts
	Removal
	Restoring
	Retention
	AgentArchives
	ArtifactSettings
	ReplyGrants
	AgentSessions
	Members
	Together
	MemberUses
	Traces
	Versions
}

// FileFor is a file of a thread, and the session that wants it.
type FileFor struct{ ThreadID, SessionID, SHA256 string }

// LeftUnread is the sessions of an agent on its computer, in no order, and
// what waits for them: one entry for each artifact and session.
type LeftUnread struct {
	Sessions []LeftSession
	Waiting  []LeftReply
}

// LeftSession is an agent session: where it works, when it started and when
// it last asked something it did not take back (zero for never).
type LeftSession struct {
	ID, Cwd, Repo      string
	StartedAt, AskedAt time.Time
}

// LeftReply is an artifact with a reply nobody picked up for the session
// For; Sent is when the latest was sent. Kind and ChangedAt are the
// artifact's.
type LeftReply struct {
	For             LeftSession
	Artifact        permissiondomain.Artifact
	Title           string
	Kind            string
	ChangedAt, Sent time.Time
}

// WaitedAnswer is a question's answer as it stands, with the sequence of the
// question's first answer (its own when it corrects none) and whether the
// session it is for made the artifact itself, as MadeBy says it, and is live,
// as SessionLiveSince says it.
type WaitedAnswer struct {
	Reply
	FirstSeq int64
	Made     bool
	Live     bool
}

// PickedUp is a reply its agent picked up, with the question it answers
// (Asked: there is one), that question's key, and the agent and computer it
// was for ("" when gone).
type PickedUp struct {
	Reply
	Asked                               bool
	Question, Key, ForAgent, ForMachine string
}

// ReadVersion is a version of an artifact a session knows.
type ReadVersion struct {
	ArtifactID string
	Version    int
}

// UpdateRow is an artifact with a version newer than the one the session
// knows (Known).
type UpdateRow struct {
	ThreadRow
	Known         int
	VersionAuthor kernel.OwnerID
	AuthorHandle  string
	ByAgent       bool
	RestoredFrom  int
}

// Store runs fn in one transaction. Repo methods on the Store itself run
// outside a transaction.
type Store interface {
	Repo
	Pages
	InTx(ctx context.Context, fn func(Repo) error) error
}

// Publisher carries a transaction's events to the live bus in sequence order:
// append through a Batch, Commit it after the transaction commits, Abort it
// otherwise (see eventlog.Bus). Released is the highest number at or below
// which every event (and so every reply) is committed.
type Publisher interface {
	Batch() *eventlog.Batch
	Released() int64
}

// Files is what the library needs from file storage.
type Files interface {
	// Confirm checks that every file's bytes are stored, recording them for
	// the owner. A post is saved only after this passes.
	Confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error
	// ConfirmWith is Confirm for a change that must cost no storage when it
	// is refused: store passes its transaction to the function it gets, after
	// its locks and before it stores a use of the files. A refused file is a
	// files.RefusedFile.
	ConfirmWith(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, store func(files.RecordFiles) error) error
	// ConfirmFor is ConfirmWith for files that by uploaded and a change of
	// owner's uses: both have them then.
	ConfirmFor(ctx context.Context, by, owner kernel.OwnerID, refs []media.FileRef, store func(files.RecordFiles) error) error
	// DownloadURL signs a link to a stored file, which downloads as name.
	DownloadURL(ctx context.Context, owner kernel.OwnerID, sha256, name string) (files.FileURL, error)
	// ReadAgentUpload reads a file the session may use, or has just uploaded.
	// fresh is that the owner had no record of it a moment ago.
	ReadAgentUpload(ctx context.Context, owner kernel.OwnerID, session string, ref media.FileRef, fresh bool, limit int64) ([]byte, error)
	// ReadConfirmed reads a file inside the callback that confirmed it.
	ReadConfirmed(ctx context.Context, ref media.FileRef, limit int64) ([]byte, error)
	WriteGenerated(ctx context.Context, owner kernel.OwnerID, ref media.FileRef, b []byte, store func(files.RecordFiles) error) error
	// Open opens the bytes of a file the owner has; the caller closes it.
	Open(ctx context.Context, owner kernel.OwnerID, sha256 string) (io.ReadCloser, error)
	// RowURLs signs a link per row to the first of its files the owner has, ""
	// when they have none of them.
	RowURLs(ctx context.Context, owner kernel.OwnerID, rows [][]media.FileRef) ([]string, error)
	// PrepareAgentUpload signs uploads for an agent, listing as existing only
	// the stored files this session uploaded.
	PrepareAgentUpload(ctx context.Context, owner kernel.OwnerID, sessionID string, refs []media.FileRef) (files.UploadResponse, error)
	// FileUse is how the session relates to a stored file.
	FileUse(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string) (files.Use, error)
	// Reuploaded reports whether the session uploaded a stored file's bytes
	// again, which makes it one of the file's uploaders.
	Reuploaded(ctx context.Context, owner kernel.OwnerID, sessionID string, ref media.FileRef) (bool, error)
	// ConfirmAgent is Confirm for an agent's post, recording the session as
	// the uploader of files confirmed for the first time.
	ConfirmAgent(ctx context.Context, owner kernel.OwnerID, sessionID string, refs []media.FileRef) error
	// DropEach deletes the bytes of files nothing uses any more (after a purge
	// forgot them), reports each file to tried and stops when it returns false.
	// It searches everything stored once per call, so call it for many files. The
	// error is that of the search: the files not reported then stay marked.
	DropEach(ctx context.Context, sha256s []string, tried func(sha256 string, err error) (goOn bool)) error
}

// Permissions decides what agents may read: the permission context's
// service, wired in by the server.
type Permissions interface {
	// Policy loads what decides v's reads of the artifacts; any other is
	// unseen to it.
	Policy(ctx context.Context, v permissiondomain.Viewer, artifactIDs ...string) (*permissiondomain.Policy, error)
	// Request is v asking the owner to read a, or with edit to edit it.
	Request(ctx context.Context, v permissiondomain.Viewer, a permissiondomain.Artifact, reason string, edit bool) (permission.OpenRequestOutput, error)
	// RequestState is where v's own access request stands.
	RequestState(ctx context.Context, v permissiondomain.Viewer, id string) (permission.OpenRequestOutput, error)
	// ArtifactAccess is who can read and edit one artifact.
	ArtifactAccess(ctx context.Context, owner kernel.OwnerID, artifactID string) (permission.ArtifactAccess, error)
}

// Sessions finds agent sessions: the access context's service, wired in by
// the server.
type Sessions interface {
	// Session returns one agent session, revoked or not, or a NotFound error.
	Session(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, error)
	// SessionNamed is Session with the name of the session's machine, "" when
	// the machine is gone.
	SessionNamed(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, string, error)
	// MachineName is a machine's name, for notifications.
	MachineName(ctx context.Context, owner kernel.OwnerID, id string) (string, error)
}

// Templates checks filled templates.
type Templates interface {
	Check(ctx context.Context, owner kernel.OwnerID, name string, version int, data json.RawMessage) (Checked, error)
}

// Checked is a validated, rendered template attachment.
type Checked struct {
	HTML    map[string]string
	Version int
	Files   []media.FileRef
	View    json.RawMessage
	// Question is set when the template asks something (the options template).
	Question *TemplateQuestion
	// Review is the template's default: posts with it ask for the owner's OK.
	Review bool
	// Pages says the view has pages. A post takes one set of them.
	Pages bool
}

// TemplateQuestion is the question a post asks: a template's, with its fixed
// choices, or a review.
type TemplateQuestion struct {
	Text    string
	Choices []string
	Review  bool
	// NameVersion asks "Approve “<title>” (version N)?" for the post's own
	// title and number, so the record says what was approved.
	NameVersion bool
}

// NewNotes is the owner's setting for how new notes start.
type NewNotes interface {
	// NewNotesFollowLevel reports whether the owner chose that new notes follow
	// their access level. Without a choice they are for the owner only.
	NewNotesFollowLevel(ctx context.Context, owner kernel.OwnerID) (bool, error)
}

// Quota gives the account's limits for artifacts and shared contributions.
// It answers from memory, inside the library's transaction.
type Quota interface {
	Limits(owner kernel.OwnerID) kernel.AccountLimits
}
