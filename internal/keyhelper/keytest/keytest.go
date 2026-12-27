// Package keytest has a small stand-in for every interface of keyhelper, for
// the tests of its parts. None does any I/O.
package keytest

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

var (
	_ keyhelper.Secret   = (*Secret)(nil)
	_ keyhelper.Relay    = (*Relay)(nil)
	_ keyhelper.Permit   = (*Permit)(nil)
	_ keyhelper.Use      = (*Use)(nil)
	_ keyhelper.Identity = (*Identity)(nil)
	_ keyhelper.Issuer   = Issue
	_ keyhelper.Clock    = (*Clock)(nil)
	_ keyhelper.Swapper  = Swapper{}
	_ keyhelper.Handler  = (*Handler)(nil)
)

// Secret is a value that remembers being wiped.
type Secret struct {
	Value []byte
	Wiped bool
}

// Bytes is the value, nil once it is wiped.
func (s *Secret) Bytes() []byte { return s.Value }

// Wipe overwrites the value.
func (s *Secret) Wipe() {
	clear(s.Value)
	s.Value, s.Wiped = nil, true
}

// Relay is a server with one request. Like the real one it hands the sealed
// bytes over once.
type Relay struct {
	mu     sync.Mutex
	ID     string
	Reply  keyhelper.CheckReply
	Err    error    // what both calls fail with
	Ended  []string // the reasons End was told
	Checks int
}

// Check answers Reply, with its sealed bytes the first time only.
func (r *Relay) Check(ctx context.Context, id string, _, _ int) (keyhelper.CheckReply, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refuses(ctx, id); err != nil {
		return keyhelper.CheckReply{}, err
	}
	r.Checks++
	out := r.Reply
	r.Reply.Sealed = nil
	return out, nil
}

// End closes the request.
func (r *Relay) End(ctx context.Context, id, reason string, _, _ int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refuses(ctx, id); err != nil {
		return err
	}
	r.Ended = append(r.Ended, reason)
	r.Reply = keyhelper.CheckReply{State: "closed", Result: reason}
	return nil
}

func (r *Relay) refuses(ctx context.Context, id string) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case r.Err != nil:
		return r.Err
	case id != r.ID:
		return keyhelper.ErrGone
	}
	return nil
}

// Permit is a leave the test gives and takes.
type Permit struct {
	mu     sync.Mutex
	lease  context.Context
	cancel context.CancelFunc
	sealed chan []byte
	ended  chan keyhelper.Ending
	done   bool
}

// NewPermit is a permit without leave that will hand sealed over, once.
func NewPermit(sealed []byte) *Permit {
	p := &Permit{sealed: make(chan []byte, 1), ended: make(chan keyhelper.Ending, 1)}
	p.sealed <- sealed
	close(p.sealed)
	return p
}

// Allow starts a new lease unless one runs or Finish was called.
func (p *Permit) Allow() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lease == nil && !p.done {
		p.lease, p.cancel = context.WithCancel(context.Background())
	}
}

// Pause ends the running lease. Allow never brings that one back.
func (p *Permit) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stop()
}

func (p *Permit) stop() {
	if p.lease != nil {
		p.cancel()
		p.lease, p.cancel = nil, nil
	}
}

// Finish pauses for good and says why. Only the first call counts.
func (p *Permit) Finish(e keyhelper.Ending) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stop()
	if p.done {
		return
	}
	p.done = true
	p.ended <- e
	close(p.ended)
}

// Allowed fails while there is no lease.
func (p *Permit) Allowed() error {
	_, err := p.Lease()
	return err
}

// Lease is the running lease.
func (p *Permit) Lease() (context.Context, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lease == nil {
		return nil, context.Canceled
	}
	return p.lease, nil
}

// Sealed gives the bytes once.
func (p *Permit) Sealed() <-chan []byte { return p.sealed }

// Ended gives what Finish said, once.
func (p *Permit) Ended() <-chan keyhelper.Ending { return p.ended }

// Use counts up to Limit requests. It never makes anybody wait.
type Use struct {
	mu         sync.Mutex
	Limit      int // 0 for no limit
	uses, last int
}

// Enter always has a place.
func (*Use) Enter() (func(), bool) { return func() {}, true }

// Start counts a request.
func (u *Use) Start(ctx, lease context.Context) (func(int), error) {
	for _, c := range []context.Context{ctx, lease} {
		if c.Err() != nil {
			return nil, c.Err()
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.Limit > 0 && u.uses >= u.Limit {
		return nil, keyhelper.ErrLimit
	}
	u.uses++
	u.last = 0
	ticket := u.uses
	return func(status int) {
		u.mu.Lock()
		defer u.mu.Unlock()
		if ticket == u.uses { // only the newest request says how the last one ended
			u.last = status
		}
	}, nil
}

// Total is what was counted, and how the newest request ended.
func (u *Use) Total() (uses, last int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.uses, u.last
}

// Identity is a helper with a key pair made from a fixed seed. It keeps in
// memory what a real one keeps on disk.
type Identity struct {
	mu      sync.Mutex
	key     ed25519.PrivateKey
	context keywire.Context
	paired  bool
	admin   keywire.Admin
	SaveErr error // what saving fails with, for a full disk
}

// NewIdentity is an unpaired helper; the same seed makes the same one.
func NewIdentity(seed byte) *Identity {
	b := make([]byte, ed25519.SeedSize)
	b[0] = seed
	return &Identity{key: ed25519.NewKeyFromSeed(b), admin: keywire.AdminNo}
}

// ID is unique for each key pair, but not in the real form.
func (i *Identity) ID() string {
	sum := sha256.Sum256(i.Public())
	return hex.EncodeToString(sum[:])
}

// Public is the key its signatures are checked with.
func (i *Identity) Public() ed25519.PublicKey { return i.key.Public().(ed25519.PublicKey) }

// Paired is whether Pair worked.
func (i *Identity) Paired() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.paired
}

// Context is what it was paired with.
func (i *Identity) Context() keywire.Context {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.context
}

// Pair signs a body that only names the server: not the real statement. The
// same server, account and computer get one again.
func (i *Identity) Pair(c keywire.Context) (keywire.Signed, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	switch {
	case !keywire.CanonicalHTTPS(c.Server):
		return keywire.Signed{}, keyhelper.ErrNotHTTPS
	case i.paired && i.context != c:
		return keywire.Signed{}, keyhelper.ErrPaired
	case i.SaveErr != nil:
		return keywire.Signed{}, i.SaveErr
	}
	i.context, i.paired = c, true
	body := []byte(c.Server)
	return keywire.Signed{Body: body, Sig: i.Sign("", body)}, nil
}

// RememberAdmin keeps the stronger warning, or fails with SaveErr.
func (i *Identity) RememberAdmin(fresh keywire.Admin) (keywire.Admin, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.SaveErr != nil {
		return "", i.SaveErr
	}
	i.admin = keywire.Strongest(i.admin, fresh)
	return i.admin, nil
}

// Sign makes a real signature.
func (i *Identity) Sign(prefix string, body []byte) []byte {
	return ed25519.Sign(i.key, append([]byte(prefix), body...))
}

// Issue makes a certificate with nothing but its name: no TLS works with it.
func Issue(name string, _, _ time.Time) (tls.Certificate, []byte, error) {
	return tls.Certificate{Certificate: [][]byte{[]byte(name)}}, []byte(name), nil
}

// Clock stands still until it is moved.
type Clock struct {
	mu    sync.Mutex
	now   time.Time
	awake time.Duration
}

// NewClock is a clock at now.
func NewClock(now time.Time) *Clock { return &Clock{now: now} }

// Move moves the time of day and the time passed, each by its own amount.
func (c *Clock) Move(day, awake time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now, c.awake = c.now.Add(day), c.awake+awake
}

// Now is the time of day.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Awake is the time passed.
func (c *Clock) Awake() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.awake
}

// Swapper checks the pass and changes nothing else.
type Swapper struct{ Reply error } // what Incoming answers

// Outgoing copies the request, pass and all.
func (Swapper) Outgoing(r *http.Request, g *keyhelper.Grant) (*http.Request, error) {
	if g.Pass == "" || r.Header.Get("Authorization") != "Bearer "+g.Pass {
		return nil, keyhelper.ErrPass
	}
	return r.Clone(r.Context()), nil
}

// Incoming answers Reply.
func (s Swapper) Incoming(*http.Response, *keyhelper.Grant) error { return s.Reply }

// Handler gives every message the same answer and closes what it is handed.
type Handler struct {
	mu    sync.Mutex
	Reply keywire.Reply
	Asked []keywire.Control
}

// Do keeps the message and answers Reply.
func (h *Handler) Do(_ context.Context, m keywire.Control) keywire.Reply {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Asked = append(h.Asked, m)
	return h.Reply
}

// Open closes the connection.
func (*Handler) Open(_ context.Context, _ string, c net.Conn) error { return c.Close() }
