package keyuse

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Repo stores the helpers and their requests.
type Repo interface {
	// LockRequests keeps every other change of a computer's helper, requests
	// and sessions out until the transaction ends.
	LockRequests(ctx context.Context, owner kernel.OwnerID, machineID string) error
	GetMachine(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.Machine, error)
	// SessionLiveSince: the session isn't revoked, nor its computer removed,
	// and it was used after that moment.
	SessionLiveSince(ctx context.Context, owner kernel.OwnerID, sessionID string, usedSince time.Time) (bool, error)

	KeyHelper(ctx context.Context, owner kernel.OwnerID, machineID string) (*keydomain.Helper, error)
	KeyHelpers(ctx context.Context, owner kernel.OwnerID) ([]*keydomain.Helper, error)
	SaveKeyHelper(ctx context.Context, h *keydomain.Helper) error

	KeyRequest(ctx context.Context, owner kernel.OwnerID, id string) (*keydomain.Request, error)
	// KeyRequestOfHelper finds a request of any account: a helper names none.
	KeyRequestOfHelper(ctx context.Context, id string) (*keydomain.Request, error)
	// KeyRequests are all of an account, the newest first.
	KeyRequests(ctx context.Context, owner kernel.OwnerID) ([]*keydomain.Request, error)
	OpenKeyRequests(ctx context.Context, owner kernel.OwnerID, machineID string) ([]*keydomain.Request, error)
	AddKeyRequest(ctx context.Context, q *keydomain.Request) error
	// SaveKeyRequest fails for a request that is stored as closed.
	SaveKeyRequest(ctx context.Context, q *keydomain.Request) error
}

// Store is Repo with transactions.
type Store interface {
	Repo
	InTx(ctx context.Context, fn func(Repo) error) error
}

// Push tells the devices signed in as one of signIns that a request waits. It
// must not keep the caller waiting, and ctx ends with the agent's call.
type Push interface {
	KeyRequested(ctx context.Context, owner kernel.OwnerID, id string, signIns []string)
}

// Agent is the agent's session that makes a call.
type Agent struct {
	Owner     kernel.OwnerID
	MachineID string
	SessionID string
}

// Person is the owner, and the sign-in they make a call with.
type Person struct {
	Owner  kernel.OwnerID
	SignIn string
}

// HelperRow is a computer's helper as its owner sees it.
type HelperRow struct {
	Machine   string
	Name      string // of the computer
	State     string
	Round     int
	Warned    keywire.Admin
	Statement string
	Sig       string
}

// RequestRow is a request as its owner sees it.
type RequestRow struct {
	ID                string
	Machine           string
	Warned            keywire.Admin
	Request           string
	Sig               string
	State             string
	Result            string
	Uses              int
	Status            int
	Mine              bool // this sign-in answered it
	LastReportMissing bool
}

// Approval is the owner allowing a computer (keydomain.Approval).
type Approval struct {
	Helper  string
	Round   int
	Warn    keywire.Admin
	Unblock bool
}

// Answer is a key, sealed for the helper that asked.
type Answer struct {
	Sealed   string
	SeenWarn keywire.Admin
}

// Warned is where a helper or a request stands, with its warning.
type Warned struct {
	State  string
	Warned keywire.Admin
}
