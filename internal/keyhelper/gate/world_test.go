package gate

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	kh "github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	name   = "registry.npmjs.org"
	pass   = "cdzpass_test"
	theKey = "npm_a-real-key"
	get    = "GET /left-pad HTTP/1.1\r\nHost: " + name + "\r\nAuthorization: Bearer " + pass + "\r\n\r\n"
	okay   = "HTTP/1.1 200 Fine\r\nContent-Length: 2\r\n\r\nok"
)

// world is a grant, a service and the gate between them. Its connections are
// pipes and its time is the bubble's, so nothing waits and nothing leaves.
type world struct {
	t       *testing.T
	g       *kh.Grant
	permit  *keytest.Permit
	use     *places
	clock   *keytest.Clock
	swap    *swapper
	dial    func(ctx context.Context, network, addr string) (net.Conn, error)
	ctx     context.Context
	program *x509.CertPool // what the program trusts
	service *x509.CertPool // what the gate trusts
	cert    tls.Certificate
	reply   func(c net.Conn, q *http.Request) // the service, after it read a request

	mu    sync.Mutex
	dials []string
	heads []string // what the service read
}

// swapper is keytest's with a key, and a say in the request and the reply.
type swapper struct {
	keytest.Swapper
	out  error
	bare bool // its requests have no header map
	in   func(*http.Response) error
}

func (s *swapper) Outgoing(r *http.Request, g *kh.Grant) (*http.Request, error) {
	out, err := s.Swapper.Outgoing(r, g)
	if s.out != nil {
		return out, s.out
	}
	if err == nil && s.bare {
		out.Header = nil
	} else if err == nil {
		out.Header.Set("Authorization", "Bearer "+string(g.Key.Bytes()))
	}
	return out, err
}

func (s *swapper) Incoming(resp *http.Response, g *kh.Grant) error {
	if s.in != nil {
		return s.in(resp)
	}
	return s.Swapper.Incoming(resp, g)
}

// places is keytest's counter with room for four, which the gate relies on.
type places struct {
	keytest.Use
	room    chan struct{}
	started func()
	mu      sync.Mutex
	done    []int
	lease   context.Context // the last one Start was given
}

func (p *places) Start(ctx, lease context.Context) (func(int), error) {
	p.mu.Lock()
	p.lease = lease
	p.mu.Unlock()
	select {
	case p.room <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-lease.Done():
		return nil, lease.Err()
	}
	done, err := p.Use.Start(ctx, lease)
	if err != nil {
		<-p.room
		return nil, err
	}
	if p.started != nil {
		p.started()
	}
	return func(status int) {
		p.mu.Lock()
		p.done = append(p.done, status)
		p.mu.Unlock()
		done(status)
		<-p.room
	}, nil
}

func issue(t *testing.T, name string, from, to time.Time) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	cert, issuer, err := keytest.Issue(name, from, to)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(issuer)
	return cert, pool
}

func newWorld(t *testing.T) *world {
	now := time.Now()
	w := &world{t: t, permit: keytest.NewPermit(nil), use: &places{room: make(chan struct{}, 4)}, clock: keytest.NewClock(now), swap: &swapper{}, ctx: t.Context()}
	w.permit.Allow()
	leaf, program := issue(t, name, now.Add(-time.Minute), now.Add(time.Hour))
	w.program = program
	w.cert, w.service = issue(t, name, now.Add(-time.Minute), now.Add(time.Hour))
	w.g = &kh.Grant{ID: "kr_1", Profile: keywire.Profiles()[0], Asked: now, Deadline: now.Add(10 * time.Minute),
		Use: w.use, Permit: w.permit, Pass: pass, Key: &keytest.Secret{Value: []byte(theKey)}, Leaf: leaf}
	w.reply = says(okay)
	w.dial = w.toService
	return w
}

// says is a service that answers every request with raw.
func says(raw string) func(net.Conn, *http.Request) {
	return func(c net.Conn, _ *http.Request) { _, _ = io.WriteString(c, raw) }
}

// buffered writes like a socket, without waiting for the reader: over a bare
// pipe a TLS alert and the rest of the other side's handshake block each other.
type buffered struct {
	net.Conn
	out  chan []byte
	over chan struct{}
	once sync.Once
}

func buffer(c net.Conn) *buffered {
	b := &buffered{Conn: c, out: make(chan []byte, 64), over: make(chan struct{})}
	go func() {
		for {
			select {
			case p := <-b.out:
				if _, err := c.Write(p); err != nil {
					return
				}
			case <-b.over:
				return
			}
		}
	}()
	return b
}

func (b *buffered) Write(p []byte) (int, error) {
	select {
	case b.out <- append([]byte{}, p...):
		return len(p), nil
	case <-b.over:
		return 0, net.ErrClosed
	}
}

func (b *buffered) Close() error {
	b.once.Do(func() { close(b.over) })
	return b.Conn.Close()
}

// toService is a connection to the world's own service.
func (w *world) toService(context.Context, string, string) (net.Conn, error) {
	near, far := net.Pipe()
	go func() {
		defer far.Close()
		c := tls.Server(far, &tls.Config{Certificates: []tls.Certificate{w.cert}, NextProtos: []string{"h2", "http/1.1"}})
		var head strings.Builder
		q, err := http.ReadRequest(bufio.NewReader(io.TeeReader(c, &head)))
		if err != nil {
			return
		}
		if p := c.ConnectionState().NegotiatedProtocol; p != "http/1.1" || q.Host != name {
			w.t.Errorf("the service was asked for %q over %q", q.Host, p)
		}
		w.mu.Lock()
		w.heads = append(w.heads, head.String())
		w.mu.Unlock()
		w.reply(c, q)
	}()
	return buffer(near), nil
}

func (w *world) deps() Deps {
	return Deps{Swap: w.swap, Clock: w.clock, Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		w.mu.Lock()
		w.dials = append(w.dials, network+" "+addr)
		w.mu.Unlock()
		return w.dial(ctx, network, addr)
	}}
}

// line is one connection of the program.
type line struct {
	t   *testing.T
	raw net.Conn
	c   net.Conn // raw, or TLS over it
	r   *bufio.Reader
	end chan error // what Serve returned
}

func (w *world) open() *line {
	near, far := net.Pipe()
	l := &line{t: w.t, raw: near, c: near, r: bufio.NewReader(near), end: make(chan error, 1)}
	go func() { l.end <- serve(w.ctx, far, w.g, w.deps(), w.service) }()
	w.t.Cleanup(func() { near.Close() })
	return l
}

// send writes without waiting: the gate may refuse before it read all.
func (l *line) send(raw string) {
	go func() { _, _ = io.WriteString(l.c, raw) }()
}

// take is the next reply with its body, status 0 when the connection was cut.
func (l *line) take(method string) (*http.Response, string) {
	l.t.Helper()
	resp, err := http.ReadResponse(l.r, &http.Request{Method: method})
	if err != nil {
		return &http.Response{}, ""
	}
	if method == http.MethodConnect && resp.StatusCode == http.StatusOK {
		return resp, "" // what follows is the tunnel
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return &http.Response{}, string(body)
	}
	return resp, string(body)
}

func (l *line) ask(raw string) int {
	l.t.Helper()
	l.send(raw)
	method, _, _ := strings.Cut(raw, " ")
	resp, _ := l.take(method)
	return resp.StatusCode
}

// tunnel is a connection that got through CONNECT and TLS.
func (w *world) tunnel() *line {
	w.t.Helper()
	l := w.open()
	if err := l.secure(&tls.Config{ServerName: name, RootCAs: w.program}); err != nil {
		w.t.Fatal(err)
	}
	return l
}

func (l *line) secure(c *tls.Config) error {
	if code := l.ask("CONNECT " + name + ":443 HTTP/1.1\r\nHost: " + name + ":443\r\n\r\n"); code != 200 {
		return errors.New("no tunnel")
	}
	t := tls.Client(l.raw, c)
	l.c, l.r = t, bufio.NewReader(t)
	return t.Handshake()
}

// over is what Serve returned; it fails while Serve still runs.
func (l *line) over() error {
	l.t.Helper()
	synctest.Wait()
	select {
	case err := <-l.end:
		return err
	default:
		l.t.Error("the connection is still served")
		return nil
	}
}

func (w *world) want(uses, last, dials int) {
	w.t.Helper()
	synctest.Wait()
	n, status := w.use.Total()
	w.mu.Lock()
	defer w.mu.Unlock()
	if n != uses || status != last || len(w.dials) != dials {
		w.t.Errorf("%d uses, last %d, %d connections to the service; want %d, %d, %d", n, status, len(w.dials), uses, last, dials)
	}
}

// each runs every case in a world of its own.
func each[T any](t *testing.T, cases map[string]T, run func(t *testing.T, w *world, c T)) {
	for title, c := range cases {
		t.Run(title, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { run(t, newWorld(t), c) })
		})
	}
}

func alone(t *testing.T, run func(t *testing.T, w *world)) {
	synctest.Test(t, func(t *testing.T) { run(t, newWorld(t)) })
}

// script is a program that sent everything at once and reads nothing.
type script struct {
	net.Conn
	*bytes.Reader
	mu     sync.Mutex
	closed bool
}

func (s *script) Read(p []byte) (int, error)       { return s.Reader.Read(p) }
func (s *script) Write(p []byte) (int, error)      { return len(p), nil }
func (s *script) SetWriteDeadline(time.Time) error { return nil }
func (s *script) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	return nil
}
