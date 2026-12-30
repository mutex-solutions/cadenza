package keyuse

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Repo stores the computers' identities, their requests and what was started.
type Repo interface {
	// LockOwner keeps the account's sign-ins from ending until the transaction
	// ends. Take it before LockRequests.
	LockOwner(ctx context.Context, owner kernel.OwnerID) error
	// CheckSignIn refuses a signed-out or expired sign-in. An app also loses
	// access on browser sign-out or removal, not on browser expiry alone.
	CheckSignIn(ctx context.Context, signIn string, now time.Time) error
	// LockRequests keeps every other change of a computer's identity,
	// requests, starts and sessions out until the transaction ends.
	LockRequests(ctx context.Context, owner kernel.OwnerID, machineID string) error
	GetMachine(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.Machine, error)
	// SessionLiveSince: the session isn't revoked, nor its computer removed,
	// and it was used after that moment.
	SessionLiveSince(ctx context.Context, owner kernel.OwnerID, sessionID string, usedSince time.Time) (bool, error)

	HelperRepo

	KeyRequest(ctx context.Context, owner kernel.OwnerID, id string) (*keydomain.Request, error)
	// KeyRequestOfHelper finds a request of any account: a computer's signed
	// calls name none.
	KeyRequestOfHelper(ctx context.Context, id string) (*keydomain.Request, error)
	// KeyRequests are all open ones of an account and the newest others, the
	// newest first.
	KeyRequests(ctx context.Context, owner kernel.OwnerID, newest int) ([]*keydomain.Request, error)
	// RunningKeyRequests are the ids of those with a command that was said to
	// run after since.
	RunningKeyRequests(ctx context.Context, owner kernel.OwnerID, since time.Time) ([]string, error)
	OpenKeyRequests(ctx context.Context, owner kernel.OwnerID, machineID string) ([]*keydomain.Request, error)
	// KeyComputers are the computers of an account with an open request, in
	// the order everybody locks them.
	KeyComputers(ctx context.Context, owner kernel.OwnerID) ([]string, error)
	// SessionKeyRequests are all open ones of a session and its newest others, the newest first.
	SessionKeyRequests(ctx context.Context, owner kernel.OwnerID, sessionID string) ([]keydomain.Past, error)
	// KeyRequestsSince are the newest of a computer that were asked after that
	// moment or aren't over, the newest first.
	KeyRequestsSince(ctx context.Context, owner kernel.OwnerID, machineID string, since time.Time) ([]keydomain.Past, error)
	AddKeyRequest(ctx context.Context, q *keydomain.Request) error
	// SaveKeyRequest fails for a request that is stored as closed, except that
	// one whose only use began may still be stopped.
	SaveKeyRequest(ctx context.Context, q *keydomain.Request) error

	RunRepo
}

// HelperRepo stores which identity each computer has.
type HelperRepo interface {
	KeyHelper(ctx context.Context, owner kernel.OwnerID, machineID string) (*keydomain.Helper, error)
	KeyHelpers(ctx context.Context, owner kernel.OwnerID) ([]*keydomain.Helper, error)
	SaveKeyHelper(ctx context.Context, h *keydomain.Helper) error
	// BarKeyHelper remembers for good that this identity was removed.
	BarKeyHelper(ctx context.Context, h *keydomain.Helper) error
	// KeyHelperBarred: the account removed the identity with this key.
	KeyHelperBarred(ctx context.Context, owner kernel.OwnerID, key string) (bool, error)
}

// RunRepo stores the starts that were allowed.
type RunRepo interface {
	AddKeyRun(ctx context.Context, r keydomain.Run) error
	KeyRun(ctx context.Context, owner kernel.OwnerID, requestID string, attempt int64) (keydomain.Run, error)
	SaveKeyReport(ctx context.Context, r keydomain.Run) error
	KeyStarts(ctx context.Context, owner kernel.OwnerID, requestID string) (keydomain.Starts, error)
	// KeyRunListed: r is among the first keydomain.MaxKept of its request.
	KeyRunListed(ctx context.Context, r keydomain.Run) (bool, error)
	// KeyRunCounts count all starts of each request that has any.
	KeyRunCounts(ctx context.Context, owner kernel.OwnerID, requestIDs []string) (map[string]RunCounts, error)
	// KeyRuns are the first keydomain.MaxKept starts of each request, with
	// their commands or without.
	KeyRuns(ctx context.Context, owner kernel.OwnerID, requestIDs []string, commands bool) (map[string][]keydomain.Run, error)
}

// RunCounts are all starts of a request, each counted once.
type RunCounts struct {
	Confirmed int64 // the key was used
	Unknown   int64 // nobody said whether it was
	DidNotRun int64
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

// Computer is one computer of an account.
type Computer struct {
	Owner     kernel.OwnerID
	MachineID string
}

// Agent is the agent's session that makes a call.
type Agent struct {
	Computer
	SessionID string
	External  string // the agent's own name of the session
	Name      string // of the agent
}

// Person is the owner, and the sign-in they make a call with.
type Person struct {
	Owner  kernel.OwnerID
	SignIn string
}

// HelperRow is a computer's identity as its owner sees it.
type HelperRow struct {
	Machine  string
	Name     string // of the computer
	HelperID string
	State    string
	Round    int

	Statement string
	Sig       string
}

// RequestRow is a request as its owner sees it. Of a removed computer's only
// the time and how it ended are left.
type RequestRow struct {
	ID       string
	Machine  string
	Name     string // of the computer
	HelperID string // the computer's identity now
	User     string // whom that one is for, which its eight words cover
	Gone     bool   // the computer has none any more
	Removed  bool   // the one that asked isn't it any more

	Request, Sig  string
	State, Result string
	Mine          bool // this sign-in answered it

	Asked, Given, Until, Closed time.Time
	Duration                    keywire.Duration

	Counts RunCounts
	Runs   []keydomain.Run
}

// Approval is the owner allowing a computer (keydomain.Approval).
type Approval struct {
	Helper string
	Round  int

	Unblock bool
}

// Pairing is the identity and the round of it that the owner looked at.
type Pairing struct {
	Helper string
	Round  int
}

// Answer is what the owner typed, sealed for the computer that asked, and for
// how long it may be used.
type Answer struct {
	Sealed   string
	Duration keywire.Duration
}

// KeyState is where a computer or a request stands. ID names the open request
// that holds the name another one asked for.
type KeyState struct {
	State string
	ID    string
}
