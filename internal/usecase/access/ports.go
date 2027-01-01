package access

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Repo is the storage access needs. Get* methods return a kernel NotFound
// error when nothing matches.
//
// Machines and agent sessions are never written back whole from a copy read
// earlier: each change writes only its own columns, and only while the
// machine isn't removed and the session isn't revoked, so no write can undo
// a removal or a revoke committed after the read.
type Repo interface {
	GetOwner(ctx context.Context) (*accessdomain.Owner, error) // the single owner
	// CreateOwner inserts the singleton owner; a Conflict error if an owner
	// exists already.
	CreateOwner(ctx context.Context, o *accessdomain.Owner) error
	// UpdateOwnerPassword changes the existing owner's password; NotFound if
	// there is no owner.
	UpdateOwnerPassword(ctx context.Context, id kernel.OwnerID, passwordHash string) error

	// Web sessions of devices approved in Local mode (device approval).
	CreateWebSession(ctx context.Context, s *accessdomain.WebSession) error
	GetWebSession(ctx context.Context, tokenHash string) (*accessdomain.WebSession, error)
	DeleteOwnerWebSessions(ctx context.Context, owner kernel.OwnerID, at time.Time) error
	DeleteWebSession(ctx context.Context, tokenHash string, at time.Time) error

	SigninRepo

	// LockOwner serializes what must not cross the deletion of an account, for
	// the rest of the transaction. Take it first (Postgres advisory lock; a
	// no-op on SQLite).
	LockOwner(ctx context.Context, owner kernel.OwnerID) error

	CreateMachine(ctx context.Context, m *accessdomain.Machine) error
	GetMachine(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.Machine, error)
	GetMachineByKeyHash(ctx context.Context, keyHash string) (*accessdomain.Machine, error)
	// TouchMachine records when a machine was last seen; nothing once it is removed.
	TouchMachine(ctx context.Context, id string, at time.Time) error
	// RenameMachine, SetMachineKey and RemoveMachine change a machine that
	// isn't removed; a NotFound error if it is, or doesn't exist.
	RenameMachine(ctx context.Context, owner kernel.OwnerID, id, name string) error
	SetMachineKey(ctx context.Context, owner kernel.OwnerID, id, keyHash string) error
	RemoveMachine(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error
	// RevokeMachineSessions revokes every live session of a machine.
	RevokeMachineSessions(ctx context.Context, owner kernel.OwnerID, machineID string, at time.Time) error
	// LockRequests holds the machine's access-request lock until the
	// transaction ends. Removing a machine takes it, as the permission
	// context does to check a machine before granting to it, so no grant
	// names a machine removed meanwhile. Minting a session key and revoking
	// a session take it too, always before they write the session.
	LockRequests(ctx context.Context, owner kernel.OwnerID, machineID string) error
	ListMachines(ctx context.Context, owner kernel.OwnerID) ([]MachineRow, error)

	// LockPairings serializes choosing and looking up codes across accounts.
	LockPairings(ctx context.Context) error
	CountLivePairings(ctx context.Context, code string, now time.Time) (int, error)
	CreatePairing(ctx context.Context, p *accessdomain.Pairing) error
	GetPairing(ctx context.Context, id string) (*accessdomain.Pairing, error)
	GetPendingPairingByCode(ctx context.Context, code string) (*accessdomain.Pairing, error)
	// CountListedPairingsFrom counts source's pending, unexpired pairings in
	// the waiting list at now.
	CountListedPairingsFrom(ctx context.Context, source string, now time.Time) (int, error)
	// ListPendingPairings returns pending pairings that have not expired at now.
	ListPendingPairings(ctx context.Context, now time.Time) ([]accessdomain.Pairing, error)
	// UpdatePairing stores p if the stored pairing still has status from; a
	// Conflict error if it moved on meanwhile.
	UpdatePairing(ctx context.Context, p *accessdomain.Pairing, from string) error
	// DeleteOldPairings deletes the pairings whose code expired before a time,
	// and the approved ones whose machine has not fetched its key by a later
	// time, with that machine. It counts the pairings.
	DeleteOldPairings(ctx context.Context, before, uncollectedBefore time.Time) (int, error)
	// DeleteKeysWithoutAccount deletes the machines, with their keys, and the
	// keys of other servers whose account doesn't exist, and counts both.
	DeleteKeysWithoutAccount(ctx context.Context) (machines, hostKeys int, err error)

	GetAgentSessionByExternal(ctx context.Context, machineID, agent, externalID string) (*accessdomain.AgentSession, error)
	// BeforeNewSession is what decides whether the machine may start a session
	// with this agent session id, or wake an idle one, in one read. A live session was used after
	// usedSince.
	BeforeNewSession(ctx context.Context, machineID, agent, externalID string, usedSince time.Time) (BeforeNewSession, error)
	// GetAgentSessionByKeyHash reads a session and its machine at one moment.
	GetAgentSessionByKeyHash(ctx context.Context, keyHash string) (*accessdomain.AgentSession, *accessdomain.Machine, error)
	GetAgentSession(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, error)
	// GetAgentSessionNamed is GetAgentSession with the name of the session's
	// machine, "" when the machine is gone, in one read.
	GetAgentSessionNamed(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, string, error)
	CreateAgentSession(ctx context.Context, s *accessdomain.AgentSession) error
	// TouchAgentSession records when a session was last used; nothing once it is revoked.
	TouchAgentSession(ctx context.Context, id string, at time.Time) error
	// RekeyAgentSession gives a live session a new key; false if it is revoked.
	RekeyAgentSession(ctx context.Context, k Rekey) (bool, error)
	// RevokeAgentSession revokes a live session; false if it was revoked already.
	RevokeAgentSession(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error)
	// ListAgentSessions lists unrevoked sessions on machines that are not
	// removed, at most limit, the most recently used first.
	ListAgentSessions(ctx context.Context, owner kernel.OwnerID, limit int) ([]SessionRow, error)
	// DeleteUnusedSessions deletes at most limit sessions last used before a
	// time that left nothing behind: nothing stored names them. A revoked one
	// stays while its machine is paired, so that its id stays refused.
	DeleteUnusedSessions(ctx context.Context, before time.Time, limit int) (int, error)

	// EndSessionAccess removes what the permission context gave a session:
	// its grants, and its open access requests and requests to publish or
	// send (closed as expired). It runs in the revoke's transaction, under the
	// machine's LockRequests, so a revoked session keeps nothing.
	EndSessionAccess(ctx context.Context, owner kernel.OwnerID, sessionID string, at time.Time) ([]EndedAccess, error)
	// EndMachineAccess does the same for a machine being removed: the grants
	// to it and to its sessions go, and its sessions' open access requests
	// close. What else they still asked closes unanswered too: questions, and
	// requests to publish or send.
	EndMachineAccess(ctx context.Context, owner kernel.OwnerID, machineID string, at time.Time) ([]EndedAccess, error)

	DeviceRepo

	AppendEvent(ctx context.Context, e *eventlogdomain.Event) error
	// AppendEventForAll is eventlog.Appender's.
	AppendEventForAll(ctx context.Context, e, member eventlogdomain.Event) ([]eventlogdomain.Event, error)
	// AddTrace writes a line into the trace of an artifact.
	AddTrace(ctx context.Context, l librarydomain.TraceLine) error
}

// BeforeNewSession is what stands before a machine starts a session: whether
// the person revoked one with the same agent session id, and how many live
// sessions the machine has.
type BeforeNewSession struct {
	Revoked bool
	Live    int
}

// EndedAccess is a grant removed, a request or question closed or a rule
// cleared when its session or machine ended.
type EndedAccess struct {
	// Kind is the event: spec.EventAccessRevoked for a grant,
	// spec.EventAccessDecided for an access request, spec.EventAccessChanged
	// for a rule, spec.EventQuestionChanged for a question and
	// spec.EventPublishDecided for a publish request.
	Kind string
	// ArtifactID is the artifact whose access changed (ThreadID in the event).
	ArtifactID string
	RefID      string // the grant, request or question; the artifact for a rule
	SessionID  string // the session it was for; "" for a grant to a machine or a rule
	QuestionNo int    // a question's number on its version
}

// Rekey is a new key for an agent session that resumed. An empty Cwd or Repo
// keeps the stored one.
type Rekey struct {
	SessionID string
	KeyHash   string
	Cwd       string
	Repo      string
	At        time.Time
}

// SessionRow is a live agent session with its machine's name.
type SessionRow struct {
	accessdomain.AgentSession
	MachineName       string
	MachineApprovedBy string
}

// MachineRow is a machine with its live session count, for listings.
type MachineRow struct {
	accessdomain.Machine
	Sessions int
}

// Store runs fn in one transaction. Repo methods on the Store itself run
// outside a transaction.
type Store interface {
	Repo
	CountActiveSessions(ctx context.Context, owner kernel.OwnerID, since time.Time, readers permissiondomain.ReaderSet) (int, error)
	InTx(ctx context.Context, fn func(Repo) error) error
	// InRead runs fn's reads on what is stored at one moment; fn can't write.
	InRead(ctx context.Context, fn func(Repo) error) error
}

// Publisher carries a transaction's events to the live bus in sequence order:
// append through a Batch, Commit it after the transaction commits, Abort it
// otherwise (see eventlog.Bus).
type Publisher interface {
	Batch() *eventlog.Batch
}
