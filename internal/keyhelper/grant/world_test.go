package grant_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/grant"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const realKey = "npm_EXAMPLE_not_a_real_key"

var (
	home    = keywire.Context{Server: "https://cadenza.example", Account: "o_abcdefghijklmnopqrstuvwx23", Machine: "m_abcdefghijklmnopqrstuvwx45"}
	errDown = errors.New("the server is down")
)

// clock runs with the time of the test. What is added to it stands for a
// computer that slept, or a clock somebody set.
type clock struct {
	mu         sync.Mutex
	start      time.Time
	day, awake time.Duration
}

func (c *clock) add(day, awake time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.day, c.awake = c.day+day, c.awake+awake
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.day)
}

func (c *clock) Awake() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Since(c.start) + c.awake
}

// permit is the stand-in, answered when the test says so.
type permit struct {
	*keytest.Permit
	sealed chan []byte
	ctx    context.Context // what Watch was given
}

func (p *permit) Sealed() <-chan []byte { return p.sealed }

// said is one end the server was told.
type said struct {
	ID, Reason string
	Uses, Last int
	At         time.Duration // since the start of the test
}

// world is a manager among stand-ins.
type world struct {
	t     *testing.T
	m     *grant.Manager
	id    *keytest.Identity
	clock *clock

	mu      sync.Mutex
	facts   func(ctx context.Context) keywire.Admin
	server  func(ctx context.Context, n int) error // answers the n-th end
	gate    func(ctx context.Context, c net.Conn, g *keyhelper.Grant) error
	issue   keyhelper.Issuer
	secret  func(n int) (keyhelper.Secret, error)
	told    []said
	checks  int
	permit  *permit
	grant   *keyhelper.Grant
	secrets []*keytest.Secret
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, id: keytest.NewIdentity(1), clock: &clock{start: time.Now()}, issue: keytest.Issue}
	t.Cleanup(func() { time.Sleep(time.Hour) }) // the last thing: ends that wait for the server run out
	w.admin(keywire.AdminNo)
	w.server = func(context.Context, int) error { return nil }
	w.gate = func(context.Context, net.Conn, *keyhelper.Grant) error { return nil }
	w.secret = func(n int) (keyhelper.Secret, error) {
		s := &keytest.Secret{Value: make([]byte, n)}
		w.secrets = append(w.secrets, s)
		return s, nil
	}
	if _, err := w.id.Pair(home); err != nil {
		t.Fatal(err)
	}
	w.restart()
	return w
}

// restart is the same helper with nothing in its memory.
func (w *world) restart() {
	w.m = grant.NewManager(grant.Deps{ID: w.id, Relay: w, Watch: w.watch, Clock: w.clock,
		Facts: func(ctx context.Context) keywire.Admin {
			w.mu.Lock()
			w.checks++
			facts := w.facts
			w.mu.Unlock()
			return facts(ctx)
		},
		Issue:  func(name string, from, to time.Time) (tls.Certificate, []byte, error) { return w.issue(name, from, to) },
		Secret: func(n int) (keyhelper.Secret, error) { w.mu.Lock(); defer w.mu.Unlock(); return w.secret(n) },
		Gate:   func(ctx context.Context, c net.Conn, g *keyhelper.Grant) error { return w.gate(ctx, c, g) }})
}

func (w *world) admin(a keywire.Admin) {
	w.setFacts(func(context.Context) keywire.Admin { return a })
}

func (w *world) watch(ctx context.Context, g *keyhelper.Grant) keyhelper.Permit {
	p := &permit{Permit: keytest.NewPermit(nil), sealed: make(chan []byte, 1), ctx: ctx}
	p.Allow()
	context.AfterFunc(ctx, p.Pause)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.permit, w.grant = p, g
	return p
}

// Check is never called: only the loop behind Watch may.
func (w *world) Check(context.Context, string, int, int) (keyhelper.CheckReply, error) {
	w.t.Error("the manager checks by itself")
	return keyhelper.CheckReply{}, errDown
}

func (w *world) End(ctx context.Context, id, reason string, uses, status int) error {
	if ctx.Err() != nil {
		return ctx.Err() // it is never sent
	}
	w.mu.Lock()
	w.told = append(w.told, said{id, reason, uses, status, time.Since(w.clock.start)})
	n, server := len(w.told), w.server
	w.mu.Unlock()
	return server(ctx, n)
}

func (w *world) ends() []said {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.told)
}

// conn is one connection of the socket.
type conn struct {
	w     *world
	ctx   context.Context
	close context.CancelFunc
}

func (w *world) connect() *conn {
	ctx, cancel := context.WithCancel(w.t.Context())
	w.t.Cleanup(cancel)
	return &conn{w, ctx, cancel}
}

func (c *conn) do(op, id string) keywire.Reply {
	return c.w.m.Do(c.ctx, keywire.Control{Op: op, ID: id})
}

func (c *conn) ask() keywire.Reply {
	return c.w.m.Do(c.ctx, keywire.Control{Op: "ask", Profile: "npm", SaysAgent: "Claude Code"})
}

func (c *conn) mustAsk() keywire.Reply {
	c.w.t.Helper()
	r := c.ask()
	if !r.OK {
		c.w.t.Fatalf("ask: %+v", r)
	}
	return r
}

// waiting starts a wait and is there when it blocks.
func (c *conn) waiting(id string) <-chan keywire.Reply {
	out := make(chan keywire.Reply, 1)
	go func() { out <- c.do("wait", id) }()
	synctest.Wait()
	return out
}

func seal(t *testing.T, request string) []byte {
	t.Helper()
	sealed, err := keywire.Seal([]byte(request), [][]byte{[]byte(realKey)})
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

// live brings a request to where the program has its pass.
func (c *conn) live() (asked, waited keywire.Reply) {
	c.w.t.Helper()
	asked = c.mustAsk()
	reply := c.waiting(asked.ID)
	c.w.permit.sealed <- seal(c.w.t, asked.Request)
	waited = <-reply
	if !waited.OK {
		c.w.t.Fatalf("wait: %+v", waited)
	}
	return asked, waited
}

// open hands the manager a connection of the program; the other end is closed
// with the test.
func (w *world) open(id string) (theirs net.Conn, done <-chan error) {
	mine, theirs := net.Pipe()
	w.t.Cleanup(func() { theirs.Close() })
	c, out := w.connect(), make(chan error, 1)
	go func() { out <- w.m.Open(c.ctx, id, mine) }()
	synctest.Wait()
	return theirs, out
}

func (w *world) wantWiped() {
	w.t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.secrets) == 0 {
		w.t.Error("no key was kept")
	}
	for _, s := range w.secrets {
		if !s.Wiped {
			w.t.Error("a key is not wiped")
		}
	}
}

func (w *world) wantFree() {
	w.t.Helper()
	next := w.connect()
	r := next.ask()
	if !r.OK {
		w.t.Errorf("the place is not free: %+v", r)
	}
	next.do("end", r.ID)
}

func (w *world) wantEnds(reasons ...string) {
	w.t.Helper()
	synctest.Wait()
	var got []string
	for _, s := range w.ends() {
		got = append(got, s.Reason)
	}
	if !slices.Equal(got, reasons) {
		w.t.Errorf("the server was told %v, want %v", got, reasons)
	}
}

func wantWhy(t *testing.T, what string, r keywire.Reply, ok bool, why string) {
	t.Helper()
	if r.OK != ok || r.Why != why {
		t.Errorf("%s: ok %v, why %q, want %v, %q", what, r.OK, r.Why, ok, why)
	}
	if !r.OK && (r.Pass != "" || r.Issuer != "" || r.Request != "" || r.Statement != "") {
		t.Errorf("%s: a refusal hands something over: %+v", what, r)
	}
	if strings.Contains(fmt.Sprint(r), realKey) {
		t.Errorf("%s: the key itself", what)
	}
}

// each runs a test in its own time for every case.
func each[T any](t *testing.T, cases map[string]T, f func(t *testing.T, w *world, x T)) {
	for name, x := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { f(t, newWorld(t), x) })
		})
	}
}

func alone(t *testing.T, f func(t *testing.T, w *world)) {
	synctest.Test(t, func(t *testing.T) { f(t, newWorld(t)) })
}

func (w *world) setFacts(f func(ctx context.Context) keywire.Admin) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.facts = f
}
