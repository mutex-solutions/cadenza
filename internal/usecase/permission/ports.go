package permission

import (
	"context"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Repo is the storage the permission context needs. Get* methods return a
// kernel NotFound error when nothing matches.
type Repo interface {
	// PolicyFor loads, in one query, the level, what agents may edit, the
	// owner's settings, the grants naming v's session or machine and the
	// owner's no to v's requests to edit; with an artifactID, only those for
	// that artifact (a single check), else all of them (a list). The level is
	// DefaultLevel and agents edit their own work when none was set.
	PolicyFor(ctx context.Context, v permissiondomain.Viewer, artifactID string) (permissiondomain.PolicyData, error)
	// Choices is the access level and what the owner's agents may edit
	// without asking, in one read: DefaultLevel and their own work when unset.
	Choices(ctx context.Context, owner kernel.OwnerID) (permissiondomain.Level, permissiondomain.AgentsEdit, error)
	SetAgentsEdit(ctx context.Context, owner kernel.OwnerID, v permissiondomain.AgentsEdit, at time.Time) error
	// EditRefusals are the sessions the owner refused to edit the artifact.
	EditRefusals(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]permissiondomain.Refusal, error)
	// LiveSessions are all the sessions used since a moment that are not
	// revoked and whose machine is not removed, the latest first.
	LiveSessions(ctx context.Context, owner kernel.OwnerID, since time.Time) ([]LiveSession, error)

	// LockOwner is the account's lock, held until the transaction ends.
	// Undoing a delete takes it too: whichever is second sees the other's
	// level or grants.
	LockOwner(ctx context.Context, owner kernel.OwnerID) error
	GetLevel(ctx context.Context, owner kernel.OwnerID) (permissiondomain.Level, error) // DefaultLevel when unset
	SetLevel(ctx context.Context, owner kernel.OwnerID, l permissiondomain.Level, at time.Time) error

	GetArtifactSetting(ctx context.Context, owner kernel.OwnerID, artifactID string) (permissiondomain.Setting, error) // the zero Setting when unset
	// SaveArtifactSetting stores s, or deletes the stored setting when s IsDefault.
	SaveArtifactSetting(ctx context.Context, owner kernel.OwnerID, s permissiondomain.Setting) error

	CreateGrant(ctx context.Context, g *permissiondomain.Grant) error // a Conflict error if the same grant exists
	GetGrant(ctx context.Context, owner kernel.OwnerID, id string) (*permissiondomain.Grant, error)
	DeleteGrant(ctx context.Context, owner kernel.OwnerID, id string) error
	// GrantFor is the grant naming exactly this session or machine for the artifact.
	GrantFor(ctx context.Context, owner kernel.OwnerID, artifactID, scope, subjectID string) (*permissiondomain.Grant, error)
	// SetGrantEdit switches a session's grant between editing and reading; a
	// NotFound error for a machine's grant or none.
	SetGrantEdit(ctx context.Context, owner kernel.OwnerID, id string, canEdit bool) error
	ListGrants(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]permissiondomain.Grant, error) // "" for all

	// CreateRequest stores a new request; a Conflict error if the session
	// already has one open for the artifact.
	CreateRequest(ctx context.Context, r *Request) error
	// LockRequests holds the machine's request lock until the transaction
	// ends, so concurrent requests count each other against the limits.
	LockRequests(ctx context.Context, owner kernel.OwnerID, machineID string) error
	// SessionLive reports whether the agent session exists, isn't revoked
	// and its machine isn't removed (read under the request lock, which
	// revoking and removing also take).
	SessionLive(ctx context.Context, owner kernel.OwnerID, sessionID string) (bool, error)
	// SubjectLive takes the request lock of the machine a grant or rule names
	// (the session's machine for spec.ScopeSession), then reports whether the
	// session is live (SessionLive) or the machine not removed. Revoking a session and
	// removing a machine take the same lock, so a grant checked here and
	// written in the same transaction never names one that ended.
	SubjectLive(ctx context.Context, owner kernel.OwnerID, scope, id string) (bool, error)
	// LockArtifact takes the artifact's row lock, which deleting it also
	// takes, and reports whether it was deleted: a request, grant or rule
	// checked here and written in the same transaction never names an
	// artifact deleted meanwhile (its delete removes them otherwise).
	LockArtifact(ctx context.Context, owner kernel.OwnerID, artifactID string) (deleted bool, err error)
	// LockRequestArtifact locks an owned artifact or the actual original a
	// member's agent may ask to read. Shared targets never permit editing.
	LockRequestArtifact(ctx context.Context, person kernel.OwnerID, id string) (permissiondomain.Artifact, error)
	GetRequest(ctx context.Context, owner kernel.OwnerID, id string) (*Request, error)
	// UpdateRequest stores r's status if the stored request is still open;
	// a Conflict error if it was answered or closed meanwhile.
	UpdateRequest(ctx context.Context, r *Request) error
	// ReopenRequest opens r again if its stored status is still was; a
	// Conflict error if it changed, or the session has asked again since.
	ReopenRequest(ctx context.Context, r *Request, was string) error
	// OpenRequest is the session's request for the artifact with status open
	// (it may have expired since).
	OpenRequest(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string) (*Request, error)
	// SetRequestReason stores the reason of r, an open request, and what it asks for.
	SetRequestReason(ctx context.Context, r *Request) error
	// DeniedRequest is the session's latest request for the artifact that
	// the owner said no to. A no to editing answers a request to read (edit
	// false) only until ForgetDenials.
	DeniedRequest(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, edit bool) (*Request, error)
	// ForgetDenials lets the sessions told no for the artifact, or with "" for
	// any, ask to read again. A no to editing still refuses editing.
	ForgetDenials(ctx context.Context, owner kernel.OwnerID, artifactID string) error
	// CountOpenRequests counts the open, unexpired requests of a session and
	// of a machine.
	CountOpenRequests(ctx context.Context, owner kernel.OwnerID, sessionID, machineID string, now time.Time) (session, machine int, err error)
	// ListOpenRequests lists open, unexpired requests, oldest first, each
	// with when the owner last denied that machine the same artifact.
	ListOpenRequests(ctx context.Context, owner kernel.OwnerID, now time.Time) ([]RequestRow, error)

	CreateMute(ctx context.Context, m *Mute) error // an existing mute is left as it is
	DeleteMute(ctx context.Context, owner kernel.OwnerID, id string) error
	GetMute(ctx context.Context, owner kernel.OwnerID, id string) (*Mute, error)
	ListMutes(ctx context.Context, owner kernel.OwnerID) ([]Mute, error)
	Muted(ctx context.Context, owner kernel.OwnerID, sessionID, machineID string) (bool, error)

	AppendEvent(ctx context.Context, e *eventlogdomain.Event) error
	// AppendEventForAll is eventlog.Appender's.
	AppendEventForAll(ctx context.Context, e, member eventlogdomain.Event) ([]eventlogdomain.Event, error)
	// AddTrace writes a line into the trace of an artifact.
	AddTrace(ctx context.Context, l librarydomain.TraceLine) error
}

// LiveSession is a session whose key works, with the names it goes by.
type LiveSession struct {
	permissiondomain.Viewer
	Agent, Machine string
	LastUsedAt     time.Time
}

// RequestRow is an open request with when its machine was last told no for
// the same artifact; zero if never.
type RequestRow struct {
	Request
	DeniedAt time.Time
}

// Store runs fn in one transaction. Repo methods on the Store itself run
// outside a transaction.
type Store interface {
	Repo
	InTx(ctx context.Context, fn func(Repo) error) error
}

// Publisher carries a transaction's events to the live bus in sequence
// order (see eventlog.Bus).
type Publisher interface {
	Batch() *eventlog.Batch
}

// Sessions finds the agent sessions that may read. The access context owns
// them; the server wires it in.
type Sessions interface {
	CountActiveSessions(ctx context.Context, owner kernel.OwnerID, since time.Time, readers permissiondomain.ReaderSet) (int, error)
}

// Artifacts finds the artifacts the owner's choices are about. The library
// owns them; the server wires it in.
type Artifacts interface {
	// Artifact describes one artifact, or returns a kernel NotFound error.
	Artifact(ctx context.Context, owner kernel.OwnerID, id string) (permissiondomain.Artifact, error)
}
