//go:build unix

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// These tests run the built program, as this user and with a folder in place
// of the computer. The server, the service and the program that uses the key
// are played here.

const (
	theKey      = "npm_MADEUP0marker0of0a0key0that0opens0nothing"
	serviceName = "registry.npmjs.org"
	patience    = 20 * time.Second // for anything that is to happen; far more than it takes
)

var built struct {
	sync.Mutex
	dir   string
	paths map[string]string
}

func TestMain(m *testing.M) {
	code := m.Run()
	if built.dir != "" {
		_ = os.RemoveAll(built.dir)
	}
	os.Exit(code)
}

// program builds the helper once for each set of tags.
func program(t *testing.T, tags string) string {
	t.Helper()
	built.Lock()
	defer built.Unlock()
	if path := built.paths[tags]; path != "" {
		return path
	}
	if built.dir == "" {
		dir, err := os.MkdirTemp("", "keyhelper-*")
		if err != nil {
			t.Fatal(err)
		}
		built.dir, built.paths = dir, map[string]string{}
	}
	path := filepath.Join(built.dir, "cadenza-keyhelper"+tags)
	args := []string{"build", "-tags", tags, "-o", path}
	if raced && tags != "" {
		args = append(args, "-race")
	}
	if said, err := exec.CommandContext(t.Context(), "go", append(args, ".")...).CombinedOutput(); err != nil { //nolint:gosec // G204: the tags are the tests' own
		t.Fatalf("build: %v\n%s", err, said)
	}
	built.paths[tags] = path
	return path
}

// handedOver is the open socket the service manager gives the helper.
type handedOver interface {
	File() (*os.File, error)
	Close() error
}

// computer is where one helper is installed.
type computer struct {
	t       *testing.T
	dir     string
	socket  handedOver
	server  *server
	service *service

	helper *exec.Cmd
	said   *bytes.Buffer
	ended  chan struct{} // closed once it ended
}

func newComputer(t *testing.T) *computer {
	t.Helper()
	dir, err := os.MkdirTemp("", "kh-*") // a socket's path has to be short
	if err != nil {
		t.Fatal(err)
	}
	ca := newAuthority(t)
	c := &computer{t: t, dir: dir}
	t.Cleanup(func() {
		if c.helper != nil {
			_ = c.helper.Process.Kill()
			<-c.ended
		}
		_ = os.Chmod(c.at("state"), 0o755) //nolint:gosec // G302: as the real one
		_ = os.RemoveAll(dir)
	})
	c.write("authority.pem", string(ca.pem))
	c.write("allowed", fmt.Sprintf("dana %d", os.Getuid()))
	c.write("self", "65534")
	c.write("admin", "no")
	if err := os.Mkdir(c.at("state"), 0o755); err != nil { //nolint:gosec // G301: anybody may read the pairing in it
		t.Fatal(err)
	}
	if c.socket, err = net.ListenUnix("unix", &net.UnixAddr{Name: c.at("control.sock"), Net: "unix"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.socket.Close() })
	c.server = newServer(t, ca)
	c.service = newService(t, ca)
	c.write("service", c.service.at)
	return c
}

func (c *computer) at(name string) string { return filepath.Join(c.dir, name) }

func (c *computer) write(name, text string) {
	c.t.Helper()
	if err := os.WriteFile(c.at(name), []byte(text), 0o600); err != nil {
		c.t.Fatal(err)
	}
}

// start is what the service manager does. before is a line for the shell.
func (c *computer) start(before ...string) {
	c.t.Helper()
	f, err := c.socket.File()
	if err != nil {
		c.t.Fatal(err)
	}
	defer f.Close()
	line := strings.Join(append(before, `exec "$0" serve`), "\n")
	c.helper = exec.Command("/bin/sh", "-c", line, program(c.t, "keyhelpertrial")) //nolint:noctx // the test ends it by a signal
	c.helper.Env = []string{"CADENZA_KEYHELPER_TRIAL=" + c.dir, "GODEBUG=x509usefallbackroots=1"}
	c.helper.ExtraFiles = []*os.File{f}
	c.said, c.ended = &bytes.Buffer{}, make(chan struct{})
	c.helper.Stdout, c.helper.Stderr = c.said, c.said
	if err := c.helper.Start(); err != nil {
		c.t.Fatal(err)
	}
	go func(cmd *exec.Cmd, ended chan struct{}) {
		defer close(ended)
		_ = cmd.Wait() // over reads the exit code
	}(c.helper, c.ended)
}

// stop sends the signal and gives the exit code, -1 for a helper that was
// killed, and how long it took. What the helper said has to be nothing of note.
func (c *computer) stop(s os.Signal) (code int, took time.Duration) {
	c.t.Helper()
	began := time.Now()
	if err := c.helper.Process.Signal(s); err != nil {
		c.t.Fatal(err)
	}
	return c.over(), time.Since(began)
}

func (c *computer) over() int {
	c.t.Helper()
	select {
	case <-c.ended:
	case <-time.After(patience):
		c.t.Fatal("the helper doesn't end")
	}
	code := c.helper.ProcessState.ExitCode()
	c.helper = nil
	if s := c.said.String(); strings.Contains(s, theKey[:12]) || strings.Contains(s, "cdzpass_") || strings.Contains(s, "DATA RACE") || strings.Contains(s, "goroutine ") {
		c.t.Errorf("the helper said %s", s)
	}
	return code
}

// line is one connection to the control socket.
type line struct {
	net.Conn
	in *bufio.Reader
}

func (l *line) Read(p []byte) (int, error) { return l.in.Read(p) }

func (c *computer) dial() *line {
	c.t.Helper()
	conn, err := net.Dial("unix", c.at("control.sock")) //nolint:noctx // the cleanup closes it
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(2 * patience))
	return &line{Conn: conn, in: bufio.NewReader(conn)}
}

func (l *line) do(m keywire.Control) (r keywire.Reply, err error) {
	if err := json.NewEncoder(l).Encode(m); err != nil {
		return r, err
	}
	answer, err := l.in.ReadBytes('\n')
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(answer, &r)
}

func (c *computer) must(l *line, m keywire.Control) keywire.Reply {
	c.t.Helper()
	r, err := l.do(m)
	if err != nil {
		c.t.Fatalf("%s: %v", m.Op, err)
	}
	return r
}

// pair ties the helper to the played server.
func (c *computer) pair() {
	c.t.Helper()
	l := c.dial()
	defer l.Close()
	r := c.must(l, keywire.Control{Op: "pair", Server: c.server.URL, Account: "o_1", Machine: "m_1"})
	if !r.OK {
		c.t.Fatalf("pairing: %s", r.Why)
	}
	c.server.meet(r)
}

// ask asks for a key and brings the request to the server, as the CLI does.
func (c *computer) ask() (l *line, id string) {
	c.t.Helper()
	l = c.dial()
	r := c.must(l, keywire.Control{Op: "ask", Profile: "npm", SaysAgent: "Claude Code"})
	if !r.OK {
		c.t.Fatalf("asking: %s", r.Why)
	}
	c.server.take(r)
	return l, r.ID
}

// live is a request that got its key.
type live struct {
	c    *computer
	line *line // the connection that asked
	id   string
	got  keywire.Reply // to the wait
}

func (c *computer) live() *live {
	c.t.Helper()
	l, id := c.ask()
	c.server.send(id, theKey)
	got := c.must(l, keywire.Control{Op: "wait", ID: id})
	if !got.OK {
		c.t.Fatalf("waiting: %s", got.Why)
	}
	return &live{c: c, line: l, id: id, got: got}
}

// client is a program that uses the helper as its proxy, with nothing but what
// the wait gave. Each connection is one of its own to the control socket.
func (g *live) client() *http.Client {
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(g.got.Issuer))
	t := &http.Transport{
		Proxy:           http.ProxyURL(&url.URL{Scheme: "http", Host: "adapter.invalid:1"}),
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			l := g.c.dial()
			if r, err := l.do(keywire.Control{Op: "open", ID: g.id}); err != nil || !r.OK {
				l.Close()
				return nil, fmt.Errorf("open: %q, %w", r.Why, errors.Join(err, errRefused))
			}
			return l, nil
		},
	}
	g.c.t.Cleanup(t.CloseIdleConnections)
	return &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

var errRefused = errors.New("not let in")

// get reads path with the pass: the whole reply, or how far it came.
func (g *live) get(hc *http.Client, path string) (status int, head http.Header, body string, err error) {
	return g.request(hc, http.MethodGet, "https://"+serviceName+path, "Bearer "+g.got.Pass)
}

func (g *live) request(hc *http.Client, method, address, pass string) (status int, head http.Header, body string, err error) {
	q, err := http.NewRequestWithContext(g.c.t.Context(), method, address, nil)
	if err != nil {
		return 0, nil, "", err
	}
	q.Header.Set("Authorization", pass)
	r, err := hc.Do(q)
	if err != nil {
		return 0, nil, "", err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	return r.StatusCode, r.Header, string(b), err
}

func (g *live) end() keywire.Reply {
	g.c.t.Helper()
	return g.c.must(g.line, keywire.Control{Op: "end", ID: g.id})
}

// server plays Cadenza: only the two calls the helper makes, and what the
// owner and the CLI do as methods.
type server struct {
	*httptest.Server
	t *testing.T

	mu     sync.Mutex
	helper ed25519.PublicKey
	rows   map[string]*row
	bodies strings.Builder // everything the helper sent
	noise  string          // comes behind each answer
	silent chan struct{}   // not nil: no call is answered until it is closed
	story  *recording
}

type row struct {
	request       string
	state, result string
	sealed        string
	uses, status  int
}

// recording plays a recorded story instead. The recording has no repeated checks: a
// check that isn't let through gets the last answer again, without the key.
type recording struct {
	played *keytest.Server
	let    int // checks that may pass, once they say
	uses   int // so many uses
	last   []byte
}

func newServer(t *testing.T, ca *authority) *server {
	t.Helper()
	s := &server{t: t, rows: map[string]*row{}}
	s.Server = httptest.NewUnstartedServer(s)
	s.TLS = &tls.Config{Certificates: []tls.Certificate{ca.issue(t, "127.0.0.1")}, MinVersion: tls.VersionTLS12}
	s.StartTLS()
	t.Cleanup(func() {
		s.speak()
		s.Close()
	})
	return s
}

// meet reads the statement of a helper as the server does.
func (s *server) meet(r keywire.Reply) {
	s.t.Helper()
	pair, err := keywire.ParsePair([]byte(r.Statement))
	sig, unread := keywire.FromBase64(r.Sig)
	if err := errors.Join(err, unread, keywire.Verify(pair.Public, keywire.PrefixPair, keywire.Signed{Body: []byte(r.Statement), Sig: sig})); err != nil {
		s.t.Fatalf("the pairing: %v", err)
	}
	if want := (keywire.Context{Server: s.URL, Account: "o_1", Machine: "m_1"}); pair.Context != want || pair.User != "dana" {
		s.t.Fatalf("paired as %+v", pair)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.helper = pair.Public
}

func (s *server) take(r keywire.Reply) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	q, err := keywire.ParseRequest([]byte(r.Request))
	sig, unread := keywire.FromBase64(r.Sig)
	if err := errors.Join(err, unread, keywire.Verify(s.helper, keywire.PrefixRequest, keywire.Signed{Body: []byte(r.Request), Sig: sig})); err != nil {
		s.t.Fatalf("the request: %v", err)
	}
	s.rows[q.ID] = &row{request: r.Request, state: "waiting"}
}

// with does something to a request, as its owner.
func (s *server) with(id string, do func(r *row)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	do(s.rows[id])
}

func (s *server) send(id, key string) {
	s.with(id, func(r *row) { r.sealed, r.state = sealed(s.t, r.request, key), "sent" })
}

func sealed(t *testing.T, request, key string) string {
	t.Helper()
	b, err := keywire.Seal([]byte(request), [][]byte{[]byte(key)})
	if err != nil {
		t.Fatal(err)
	}
	return keywire.Base64(b)
}

func (s *server) row(id string) row {
	s.mu.Lock()
	defer s.mu.Unlock()
	return *s.rows[id]
}

func (s *server) fallSilent() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.silent = make(chan struct{})
}

func (s *server) speak() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.silent != nil {
		close(s.silent)
		s.silent = nil
	}
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	silent := s.silent
	s.mu.Unlock()
	if silent != nil {
		<-silent
		panic(http.ErrAbortHandler) // the call is lost
	}
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bodies.Write(body)
	status, answer := s.answer(r, body)
	if s.noise != "" {
		c, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			s.t.Error(err)
			return
		}
		defer c.Close()
		fmt.Fprintf(c, "HTTP/1.1 %d OK\r\nContent-Length: %d\r\n\r\n%s%s", status, len(answer), answer, s.noise)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(answer) //nolint:gosec // G705: JSON, for the helper alone
}

func (s *server) answer(r *http.Request, body []byte) (int, []byte) {
	if s.story != nil {
		return s.story.answer(r, body)
	}
	var post keywire.Post
	_ = json.Unmarshal(body, &post)
	says, err := keywire.ParseStatement([]byte(post.Statement))
	sig, unread := keywire.FromBase64(post.Sig)
	signed := keywire.Verify(s.helper, keywire.PrefixStatement, keywire.Signed{Body: []byte(post.Statement), Sig: sig})
	if err := errors.Join(err, unread, signed); err != nil || time.Since(time.Unix(says.At, 0)).Abs() > 2*time.Minute {
		s.t.Errorf("the statement %q: %v", post.Statement, err)
		return http.StatusForbidden, nil
	}
	row := s.rows[says.ID]
	if row == nil {
		return http.StatusNotFound, nil
	}
	out := keywire.State{}
	switch {
	case row.state == "closed":
	case r.URL.Path == keywire.EndPath(says.ID) && says.Op == keywire.OpEnd:
		row.state, row.result, row.uses, row.status, row.sealed = "closed", says.Reason, says.Uses, says.Status, ""
	case r.URL.Path == keywire.CheckPath(says.ID) && says.Op == keywire.OpCheck:
		row.uses, row.status = says.Uses, says.Status
		if row.state == "sent" {
			row.state, out.Sealed, row.sealed = "live", row.sealed, ""
		}
	default:
		s.t.Errorf("%s says %s", r.URL.Path, says.Op)
	}
	out.State, out.Result = row.state, row.result
	answer, _ := json.Marshal(out)
	return http.StatusOK, answer
}

func (s *recording) answer(r *http.Request, body []byte) (int, []byte) {
	if strings.HasSuffix(r.URL.Path, "/check") {
		var post keywire.Post
		_ = json.Unmarshal(body, &post)
		if says, err := keywire.ParseStatement([]byte(post.Statement)); s.let == 0 || err != nil || says.Uses != s.uses {
			return http.StatusOK, s.last
		}
		s.let--
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	w := httptest.NewRecorder()
	s.played.ServeHTTP(w, r)
	var said keywire.State
	_ = json.Unmarshal(w.Body.Bytes(), &said)
	said.Sealed = ""
	s.last, _ = json.Marshal(said)
	return w.Code, w.Body.Bytes()
}

// service plays the registry, byte by byte.
type service struct {
	at string

	mu    sync.Mutex
	asked []*http.Request
	// reply is what a request gets; gone ends when the helper closed.
	reply func(w io.Writer, q *http.Request, gone <-chan struct{})
}

const plainReply = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 16\r\n\r\n{\"private\":true}"

func newService(t *testing.T, ca *authority) *service {
	t.Helper()
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{ca.issue(t, serviceName)}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	s := &service{at: l.Addr().String()}
	s.says(plainReply)
	var all sync.WaitGroup
	t.Cleanup(func() {
		l.Close()
		all.Wait()
	})
	all.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			all.Go(func() { s.serve(c) })
		}
	})
	return s
}

func (s *service) serve(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * patience))
	in := bufio.NewReader(c)
	q, err := http.ReadRequest(in)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.asked = append(s.asked, q)
	reply := s.reply
	s.mu.Unlock()
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		_, _ = in.ReadByte()
	}()
	reply(c, q, gone)
}

func (s *service) does(reply func(w io.Writer, q *http.Request, gone <-chan struct{})) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reply = reply
}

func (s *service) says(reply string) {
	s.does(func(w io.Writer, _ *http.Request, _ <-chan struct{}) { _, _ = io.WriteString(w, reply) })
}

func (s *service) requests() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked
}

// authority is a made-up one for certificates.
type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
}

func newAuthority(t *testing.T) *authority {
	t.Helper()
	a := &authority{cert: &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "made up for a test"}, IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}}
	der := a.sign(t, a.cert, nil)
	var err error
	if a.cert, err = x509.ParseCertificate(der); err != nil {
		t.Fatal(err)
	}
	a.pem = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return a
}

// sign signs about with the authority's key; without a key it makes that first.
func (a *authority) sign(t *testing.T, about *x509.Certificate, key *ecdsa.PrivateKey) []byte {
	t.Helper()
	if key == nil {
		var err error
		if key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
			t.Fatal(err)
		}
		a.key = key
	}
	der, err := x509.CreateCertificate(rand.Reader, about, a.cert, key.Public(), a.key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func (a *authority) issue(t *testing.T, name string) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	about := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: a.cert.NotBefore, NotAfter: a.cert.NotAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if ip := net.ParseIP(name); ip != nil {
		about.IPAddresses = []net.IP{ip}
	} else {
		about.DNSNames = []string{name}
	}
	return tls.Certificate{Certificate: [][]byte{a.sign(t, about, key)}, PrivateKey: key}
}

// eventually waits for something another process does.
func eventually(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(patience); !is(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("it never happened: %s", what)
		}
	}
}
