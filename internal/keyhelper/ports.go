// Package keyhelper holds what the parts of the key helper share. The helper
// is a small program under an account of its own. It keeps a key an agent's
// program may use, so that the agent never sees the key. Nothing here works
// yet: these are the interfaces its parts are built against.
package keyhelper

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Secret is a value in memory that can be wiped.
type Secret interface {
	Bytes() []byte
	Wipe()
}

// Ending is why a request ended.
type Ending struct {
	Reason string // the helper's reason, or the server's result
	Closed bool   // the server closed it already, so nothing is reported
}

// CheckReply is what the server says about a running request.
type CheckReply struct {
	State, Result string
	Sealed        []byte
}

// What the parts tell each other.
var (
	ErrGone     = errors.New("gone")           // the server doesn't know the request
	ErrPass     = errors.New("pass")           // the program showed no pass, or a wrong one
	ErrEcho     = errors.New("echo")           // a reply had the key in it
	ErrLimit    = errors.New("limit")          // the key was used as often as it may be
	ErrPaired   = errors.New("already paired") // the helper belongs to another server, account or computer
	ErrNotHTTPS = errors.New("not https")      // the server's address is not an https origin
)

// Relay speaks to the server.
type Relay interface {
	// Check asks whether the request may go on. ErrGone: the server doesn't
	// know the id.
	Check(ctx context.Context, id string, uses, status int) (CheckReply, error)
	// End reports that the request is over. Nil once it is closed; ErrGone
	// when the server doesn't know the id or the call.
	End(ctx context.Context, id, reason string, uses, status int) error
}

// Permit is the server's leave to use a key, asked for again and again.
type Permit interface {
	// Allowed is a look at this moment. It never stands in for Lease.
	Allowed() error
	// Lease lives as long as the leave does without a break. A later leave is
	// another lease. An error while there is none.
	Lease() (context.Context, error)
	// Sealed gives the sealed answer, once.
	Sealed() <-chan []byte
	// Ended gives why the leave is over for good, once.
	Ended() <-chan Ending
}

// Use counts the connections and requests of one grant.
type Use interface {
	// Enter takes a place for a connection that has not shown the pass yet.
	Enter() (leave func(), ok bool)
	// Start waits for a place among the running requests and counts one.
	// done gets the reply's status, 0 without a whole reply. ErrLimit when
	// the grant is used up.
	Start(ctx, lease context.Context) (done func(status int), err error)
	// Total is how many requests were counted and the last one's status.
	Total() (uses, last int)
}

// Grant is one request that got its key. Key, Pass and Leaf are set once,
// before the first connection is taken.
type Grant struct {
	ID              string
	Profile         keywire.Profile
	Asked, Deadline time.Time
	AskedAwake      time.Duration // Clock.Awake when it was asked
	Admin           keywire.Admin
	Use             Use
	Permit          Permit
	Pass            string // what the program shows instead of the key
	Key             Secret
	Leaf            tls.Certificate
}

// Identity is the helper's own key pair and the server it belongs to.
type Identity interface {
	ID() string
	Public() ed25519.PublicKey
	Paired() bool
	Context() keywire.Context
	// Pair ties the helper to c, on disk before it answers. For the c it is
	// tied to already it answers again, with a fresh statement and the same
	// key. ErrNotHTTPS comes first, then ErrPaired for any other c.
	Pair(c keywire.Context) (keywire.Signed, error)
	// RememberAdmin keeps the stronger of the kept warning and fresh in one
	// step, and returns it.
	RememberAdmin(fresh keywire.Admin) (keywire.Admin, error)
	Sign(prefix string, body []byte) []byte
}

// Issuer makes a certificate for name, and the certificate to trust it by.
type Issuer func(name string, from, to time.Time) (cert tls.Certificate, issuerPEM []byte, err error)

// Clock has the time of day, and the time passed counting sleep.
type Clock interface {
	Now() time.Time
	Awake() time.Duration
}

// Swapper puts the key in place of the pass, and keeps the key out of replies.
type Swapper interface {
	// Outgoing makes the request for the service. ErrPass.
	Outgoing(r *http.Request, g *Grant) (*http.Request, error)
	// Incoming checks the reply. ErrEcho, also from reading the body it wraps.
	Incoming(resp *http.Response, g *Grant) error
}

// Handler answers the control socket.
type Handler interface {
	Do(ctx context.Context, m keywire.Control) keywire.Reply
	Open(ctx context.Context, id string, c net.Conn) error
}
