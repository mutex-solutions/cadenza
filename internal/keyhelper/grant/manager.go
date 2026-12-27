package grant

import (
	"context"
	"crypto/hpke"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// checkTime is how long the look at the administrator rights may take.
const checkTime = 5 * time.Second

// Why the helper says no, where the reason is not how a request ended.
const (
	whyNotPaired = "not_paired"
	whyNotHTTPS  = "not_https"
	whyPaired    = "paired"
	whyBusy      = "busy"
	whyClosed    = "closed"
	whyFailed    = "failed"
)

// Deps are the parts a Manager works with.
type Deps struct {
	ID     keyhelper.Identity
	Relay  keyhelper.Relay
	Watch  func(ctx context.Context, g *keyhelper.Grant) keyhelper.Permit
	Facts  func(ctx context.Context) keywire.Admin
	Issue  keyhelper.Issuer
	Secret func(n int) (keyhelper.Secret, error)
	Clock  keyhelper.Clock
	Gate   func(ctx context.Context, c net.Conn, g *keyhelper.Grant) error
}

// Manager answers the control socket and keeps the one request that lives. It
// knows a connection by the context its messages come with.
type Manager struct {
	d Deps

	mu      sync.Mutex
	asking  bool     // the place is taken, its request isn't written yet
	run     *running // has the place
	reports int      // ends the server hasn't taken yet
	results map[context.Context]result
}

var _ keyhelper.Handler = (*Manager)(nil)

// NewManager is a helper without a request.
func NewManager(d Deps) *Manager {
	return &Manager{d: d, results: map[context.Context]result{}}
}

// running is a request from its ask to its end.
type running struct {
	grant *keyhelper.Grant
	ctx   context.Context // ends with the connection that asked, or with the request
	stop  context.CancelFunc
	asker context.Context
	priv  hpke.PrivateKey // opens the answer; only wait uses it
	body  []byte          // the signed request

	// Under Manager.mu.
	waited  bool // the program waits, so the server knows the request
	live    bool // it has its key
	closing bool // nothing new begins

	users sync.WaitGroup // whoever may still touch the key or the counter
	over  chan struct{}  // closed once the key is wiped and the place is free
	why   string         // set before over is closed
}

// Do answers one message.
func (m *Manager) Do(ctx context.Context, c keywire.Control) keywire.Reply {
	switch c.Op {
	case "hello":
		return keywire.Reply{OK: true, Paired: m.d.ID.Paired(), Helper: m.d.ID.ID(), Admin: m.facts(ctx)}
	case "pair":
		return m.pair(keywire.Context{Server: c.Server, Account: c.Account, Machine: c.Machine})
	case "ask":
		return m.ask(ctx, c)
	case "wait":
		return m.wait(ctx, c.ID)
	case "open":
		if !m.opens(c.ID) {
			return keywire.Reply{Why: whyClosed}
		}
		return keywire.Reply{OK: true}
	case "end":
		return m.finish(ctx, c.ID)
	}
	return keywire.Reply{Why: whyFailed}
}

// facts is the fresh warning. A look that takes too long found nothing out.
func (m *Manager) facts(ctx context.Context) keywire.Admin {
	ctx, cancel := context.WithTimeout(ctx, checkTime)
	defer cancel()
	found := m.d.Facts(ctx)
	if ctx.Err() != nil {
		return keywire.Strongest(found, keywire.AdminUnknown)
	}
	return found
}

func (m *Manager) pair(c keywire.Context) keywire.Reply {
	s, err := m.d.ID.Pair(c)
	switch {
	case errors.Is(err, keyhelper.ErrNotHTTPS):
		return keywire.Reply{Why: whyNotHTTPS}
	case errors.Is(err, keyhelper.ErrPaired):
		return keywire.Reply{Why: whyPaired}
	case err != nil:
		return keywire.Reply{Why: whyFailed}
	}
	return keywire.Reply{OK: true, Statement: string(s.Body), Sig: keywire.Base64(s.Sig)}
}

// opens is whether a connection may use the key of request id now.
func (m *Manager) opens(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current(id) != nil
}

// current is the request id if it may be used now. The caller holds m.mu.
func (m *Manager) current(id string) *running {
	r := m.run
	if r == nil || r.grant.ID != id || !r.live || r.closing || r.ctx.Err() != nil || timeUp(m.d.Clock, r.grant) != "" {
		return nil
	}
	return r
}

// Open carries one connection of the program, and closes it.
func (m *Manager) Open(ctx context.Context, id string, c net.Conn) error {
	defer c.Close()
	m.mu.Lock()
	r := m.current(id)
	if r == nil {
		m.mu.Unlock()
		return errors.New("the request is over")
	}
	r.users.Add(1)
	m.mu.Unlock()
	err := m.serve(ctx, r, c)
	if errors.Is(err, keyhelper.ErrEcho) {
		m.end(ctx, r, keyhelper.Ending{Reason: keywire.EndEcho})
	}
	return err
}

func (m *Manager) serve(ctx context.Context, r *running, c net.Conn) error {
	defer r.users.Done()
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(r.ctx, cancel)() //nolint:contextcheck // the end of the request cuts every connection
	// Closing it wakes a gate that reads or writes.
	defer context.AfterFunc(work, func() { c.Close() })()
	return m.d.Gate(work, c, r.grant)
}
