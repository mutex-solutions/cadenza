package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Repo is the storage access needs. Get* methods return a kernel NotFound
// error when nothing matches.
type Repo interface {
	GetOwner(ctx context.Context) (*Owner, error)  // the single owner
	SaveOwner(ctx context.Context, o *Owner) error // insert or update

	CreateWebSession(ctx context.Context, s *WebSession) error
	GetWebSession(ctx context.Context, tokenHash string) (*WebSession, error)
	DeleteWebSession(ctx context.Context, tokenHash string) error

	CreateMachine(ctx context.Context, m *Machine) error
	GetMachine(ctx context.Context, owner kernel.OwnerID, id string) (*Machine, error)
	GetMachineByKeyHash(ctx context.Context, keyHash string) (*Machine, error)
	UpdateMachine(ctx context.Context, m *Machine) error
	// LockRequests holds the machine's access-request lock until the
	// transaction ends. Removing a machine takes it, as the permission
	// context does to check a machine before granting to it, so no grant
	// names a machine removed meanwhile.
	LockRequests(ctx context.Context, owner kernel.OwnerID, machineID string) error
	ListMachines(ctx context.Context, owner kernel.OwnerID) ([]MachineRow, error)

	CreatePairing(ctx context.Context, p *Pairing) error
	GetPairing(ctx context.Context, id string) (*Pairing, error)
	GetPendingPairingByCode(ctx context.Context, code string) (*Pairing, error)
	UpdatePairing(ctx context.Context, p *Pairing) error

	GetAgentSessionByExternal(ctx context.Context, machineID, agent, externalID string) (*AgentSession, error)
	GetAgentSessionByKeyHash(ctx context.Context, keyHash string) (*AgentSession, error)
	GetAgentSession(ctx context.Context, owner kernel.OwnerID, id string) (*AgentSession, error)
	CreateAgentSession(ctx context.Context, s *AgentSession) error
	UpdateAgentSession(ctx context.Context, s *AgentSession) error
	// ListAgentSessions lists unrevoked sessions on machines that are not removed.
	ListAgentSessions(ctx context.Context, owner kernel.OwnerID) ([]SessionRow, error)

	// EndSessionAccess removes what the permission context gave a session:
	// its grants, and its open access requests (closed as expired). It runs
	// in the revoke's transaction, so a revoked session keeps nothing.
	EndSessionAccess(ctx context.Context, owner kernel.OwnerID, sessionID string) ([]EndedAccess, error)

	AppendEvent(ctx context.Context, e *eventlog.Event) error
}

// EndedAccess is a grant removed or a request closed when its session ended.
type EndedAccess struct {
	Kind       string // spec.EventAccessRevoked for a grant, spec.EventAccessDecided for a request
	ArtifactID string
	RefID      string // the grant or request
}

// SessionRow is a live agent session with its machine's name.
type SessionRow struct {
	AgentSession
	MachineName string
}

// MachineRow is a machine with its live session count, for listings.
type MachineRow struct {
	Machine
	Sessions int
}

// Store runs fn in one transaction. Repo methods on the Store itself run
// outside a transaction.
type Store interface {
	Repo
	InTx(ctx context.Context, fn func(Repo) error) error
}

// Publisher carries a transaction's events to the live bus in sequence order:
// append through a Batch, Commit it after the transaction commits, Abort it
// otherwise (see eventlog.Bus).
type Publisher interface {
	Batch() *eventlog.Batch
}
