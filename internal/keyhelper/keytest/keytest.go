// Package keytest has what the tests of the key helper's parts stand on: a
// small stand-in for every interface of keyhelper (this file), and the talks
// and calls between the parts, to play either side of them (transcripts.go,
// play.go). None does any I/O, none is safe, and no real key may ever be given
// to one: they keep it where anybody can read it.
package keytest

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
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
// bytes over once, and what closed the request first stays.
type Relay struct {
	mu     sync.Mutex
	ID     string
	Reply  keyhelper.CheckReply
	Err    error    // what both calls fail with
	Ended  []string // every reason End was told, also after the first
	Checks int
	Told   []Count // what each call said, in order
	// Uses and Last are what the server keeps of it: the most uses, and how the
	// last one ended.
	Uses, Last int
}

// Count is what the helper says of its use in one call.
type Count struct{ Uses, Last int }

const closed = "closed"

// Check answers Reply, with its sealed bytes the first time only.
func (r *Relay) Check(ctx context.Context, id string, uses, status int) (keyhelper.CheckReply, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refuses(ctx, id); err != nil {
		return keyhelper.CheckReply{}, err
	}
	r.Checks++
	r.Told = append(r.Told, Count{uses, status})
	if r.Reply.State != closed && (uses > r.Uses || uses == r.Uses && r.Last == 0) {
		r.Uses, r.Last = uses, status
	}
	out := r.Reply
	r.Reply.Sealed = nil
	return out, nil
}

// End closes the request with the final count. Once it is closed, another end
// is heard and changes nothing.
func (r *Relay) End(ctx context.Context, id, reason string, uses, status int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refuses(ctx, id); err != nil {
		return err
	}
	r.Ended, r.Told = append(r.Ended, reason), append(r.Told, Count{uses, status})
	if r.Reply.State == closed {
		return nil
	}
	if uses < r.Uses {
		return fmt.Errorf("the end says %d uses after %d", uses, r.Uses)
	}
	r.Uses, r.Last = uses, status
	r.Reply = keyhelper.CheckReply{State: closed, Result: reason}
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

// Use counts up to Limit requests. It makes nobody wait unless it is Busy.
type Use struct {
	mu         sync.Mutex
	Limit      int  // 0 for no limit
	Places     int  // for connections that haven't shown the pass; 0 for no limit
	Busy       bool // every running place is taken, for good
	entered    int
	uses, last int
}

// Enter takes one of Places.
func (u *Use) Enter() (func(), bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.Places > 0 && u.entered >= u.Places {
		return nil, false
	}
	u.entered++
	return sync.OnceFunc(func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.entered--
	}), true
}

// Start counts a request. While Busy it waits until one of the two is over.
func (u *Use) Start(ctx, lease context.Context) (func(int), error) {
	if u.Busy {
		select {
		case <-ctx.Done():
		case <-lease.Done():
		}
	}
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
	Now     func() time.Time // when it signs a pairing; nil for the start of 2027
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

// ID is the name of its key.
func (i *Identity) ID() string { return keywire.HelperID(i.Public()) }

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

// Pair gives the statement of a helper of the user dana. The same server,
// account and computer get one again.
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
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if i.Now != nil {
		at = i.Now()
	}
	body := i.statement(c, at)
	return keywire.Signed{Body: body, Sig: i.Sign(keywire.PrefixPair, body)}, nil
}

func (i *Identity) statement(c keywire.Context, at time.Time) []byte {
	return keywire.EncodePair(keywire.Pair{Context: c, User: "dana", Helper: i.ID(), OS: "linux", Public: i.Public(), At: at.Unix()})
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

// Issue makes a certificate for name that is its own issuer, with a number of
// its own. TLS works with it.
func Issue(name string, from, to time.Time) (tls.Certificate, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	about := &x509.Certificate{DNSNames: []string{name}, NotBefore: from, NotAfter: to, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, about, about, key.Public(), key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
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
	On    []context.Context // the connection each was asked on
}

// Do keeps the message and answers Reply.
func (h *Handler) Do(ctx context.Context, m keywire.Control) keywire.Reply {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Asked, h.On = append(h.Asked, m), append(h.On, ctx)
	return h.Reply
}

// Open closes the connection.
func (*Handler) Open(_ context.Context, _ string, c net.Conn) error { return c.Close() }
