//go:build unix

package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func started(t *testing.T) *computer {
	t.Helper()
	c := newComputer(t)
	c.start()
	c.pair()
	return c
}

func TestAProgramUsesAKeyItNeverGets(t *testing.T) {
	t.Parallel()
	c := started(t)
	g := c.live()
	hc := g.client()
	status, _, body, err := g.get(hc, "/private")
	if err != nil || status != 200 || body != `{"private":true}` {
		t.Fatalf("the package: %d, %q, %v", status, body, err)
	}
	g.refusesTheRest()
	if asked := c.service.requests(); len(asked) != 1 || asked[0].Header.Get("Authorization") != "Bearer "+theKey || asked[0].Host != serviceName {
		t.Errorf("the service was asked %d times, want once with the key", len(asked))
	}
	g.endsKnown(keywire.Reply{Why: "exit", Uses: 1, Last: 200})
	if _, _, _, err := g.get(g.client(), "/private"); err == nil {
		t.Error("the pass works after the end")
	}
	if code, _ := c.stop(syscall.SIGTERM); code != 0 {
		t.Errorf("exit %d", code)
	}
	c.noTraceOf(theKey, g.got.Pass)
}

// refusesTheRest: what isn't a read of the one service with the pass gets no
// way there.
func (g *live) refusesTheRest() {
	t := g.c.t
	t.Helper()
	for what, bad := range map[string]struct {
		method, address, pass string
		want                  int
	}{
		"a wrong pass":   {"GET", "https://" + serviceName + "/", "Bearer cdzpass_no", http.StatusProxyAuthRequired},
		"another method": {"POST", "https://" + serviceName + "/", "Bearer " + g.got.Pass, http.StatusBadRequest},
	} {
		if status, _, _, err := g.request(g.client(), bad.method, bad.address, bad.pass); status != bad.want {
			t.Errorf("%s: %d, %v, want %d", what, status, err, bad.want)
		}
	}
	if status, _, _, err := g.request(g.client(), "GET", "https://example.com/", "Bearer "+g.got.Pass); err == nil {
		t.Errorf("another service: %d, want no way there", status)
	}
}

// endsKnown ends the request; the program and the server hear the same.
func (g *live) endsKnown(want keywire.Reply) {
	t := g.c.t
	t.Helper()
	if r := g.end(); r.Why != want.Why || r.Uses != want.Uses || r.Last != want.Last {
		t.Errorf("the end: %+v", r)
	}
	eventually(t, "the server knows the end", func() bool { return g.c.server.row(g.id).state == "closed" })
	if r := g.c.server.row(g.id); r.result != want.Why || r.uses != want.Uses || r.status != want.Last {
		t.Errorf("the server heard %+v", r)
	}
}

// noTraceOf looks through everything the helper wrote or sent.
func (c *computer) noTraceOf(secrets ...string) {
	c.t.Helper()
	c.server.mu.Lock()
	places := map[string]string{"to the server": c.server.bodies.String()}
	c.server.mu.Unlock()
	if err := filepath.WalkDir(c.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(path) //nolint:gosec // G122: the test's own folder
		places[path] = string(b)
		return err
	}); err != nil {
		c.t.Fatal(err)
	}
	if len(places) < 5 {
		c.t.Errorf("only %d places were looked at", len(places))
	}
	for place, text := range places {
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				c.t.Errorf("%s has a secret in it", place)
			}
		}
	}
}

func TestAKeyInAReplyNeverReachesTheProgram(t *testing.T) {
	t.Parallel()
	c := started(t)
	long := strings.Repeat("0123456789abcdef", 200<<10/16)
	chunk := func(s string) string { return fmt.Sprintf("%x\r\n%s\r\n", len(s), s) }
	withBody := func(first, body string) string {
		return fmt.Sprintf("HTTP/1.1 %s\r\nContent-Length: %d\r\n\r\n%s", first, len(body), body)
	}
	const chunked = "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n"
	for _, r := range []struct{ where, reply, ends string }{
		{"in a header", "HTTP/1.1 200 OK\r\nX-Token: a " + theKey + "\r\nContent-Length: 0\r\n\r\n", "echo"},
		{"as the name of a header", "HTTP/1.1 200 OK\r\n" + theKey + ": 1\r\nContent-Length: 0\r\n\r\n", "echo"},
		{"in the reason text", withBody("401 no "+theKey, "no"), "echo"},
		{"in a redirect", "HTTP/1.1 302 Found\r\nLocation: https://example.com/?t=" + theKey + "\r\nContent-Length: 0\r\n\r\n", "echo"},
		{"in a cookie", "HTTP/1.1 200 OK\r\nSet-Cookie: t=" + theKey + "\r\nContent-Length: 0\r\n\r\n", "echo"},
		{"in an interim reply", "HTTP/1.1 103 Early Hints\r\nLink: " + theKey + "\r\n\r\n" + plainReply, "echo"},
		{"in an unclear header", "HTTP/1.1 200 OK\r\nX Token : " + theKey + "\r\nContent-Length: 0\r\n\r\n", "echo"},
		{"in the body", withBody("200 OK", theKey), "echo"},
		{"in the body of an error", withBody("403 Forbidden", "not with "+theKey), "echo"},
		{"late in the body", withBody("200 OK", long+theKey+long), "echo"},
		{"at the end of the body", withBody("200 OK", long+theKey), "echo"},
		{"across two chunks", chunked + "\r\n" + chunk(long+theKey[:20]) + chunk(theKey[20:]) + "0\r\n\r\n", "echo"},
		{"in chunks of one letter", chunked + "\r\n" + strings.Join(strings.Split(chunkEach(theKey), "|"), "") + "0\r\n\r\n", "echo"},
		{"in a trailer, which is dropped", chunked + "Trailer: X-Token\r\n\r\n" + chunk("fine") + "0\r\nX-Token: " + theKey + "\r\n\r\n", "exit"},
		{"in a packed body, which is refused", "HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nContent-Length: 2\r\n\r\n\x1f\x8b", "exit"},
		{"nowhere", withBody("200 OK", long), "exit"},
	} {
		c.service.says(r.reply)
		g := c.live()
		status, head, body, _ := g.get(g.client(), "/")
		if got := fmt.Sprint(status, head) + body; strings.Contains(strings.ToLower(got), strings.ToLower(theKey[:8])) {
			t.Errorf("%s: a part of the key reached the program", r.where)
		}
		if r.where == "nowhere" && body != long {
			t.Errorf("a long reply without the key: %d letters came, want %d", len(body), len(long))
		}
		if r.ends == "echo" {
			eventually(t, r.where+": the server knows the end", func() bool { return c.server.row(g.id).state == "closed" })
			if _, _, _, err := g.get(g.client(), "/"); err == nil {
				t.Errorf("%s: the key is still used", r.where)
			}
		}
		if end := g.end(); end.Why != r.ends {
			t.Errorf("%s: ended with %s, want %s", r.where, end.Why, r.ends)
		}
		g.line.Close()
	}
}

// chunkEach is s in chunks of one letter.
func chunkEach(s string) string {
	var out strings.Builder
	for i := range len(s) {
		out.WriteString("1\r\n" + s[i:i+1] + "\r\n|")
	}
	return out.String()
}

// half sends half a reply, says so, and waits until the helper goes away.
func half(begun chan<- struct{}) func(io.Writer, *http.Request, <-chan struct{}) {
	return func(w io.Writer, _ *http.Request, gone <-chan struct{}) {
		_, _ = io.WriteString(w, "HTTP/1.1 200 OK\r\nContent-Length: 100000\r\n\r\n"+strings.Repeat("a", 50000))
		begun <- struct{}{}
		<-gone
	}
}

func TestASignalEndsWhatIsOpenAndTheServerHears(t *testing.T) {
	t.Parallel()
	for _, s := range []os.Signal{syscall.SIGTERM, os.Interrupt, syscall.SIGHUP, syscall.SIGQUIT} {
		for name, begin := range map[string]func(c *computer) (id string, uses, last int, cut <-chan error){
			"asked": func(c *computer) (string, int, int, <-chan error) {
				l, id := c.ask()
				return id, 0, 0, reads(l)
			},
			"waiting": func(c *computer) (string, int, int, <-chan error) {
				l, id := c.ask()
				if _, err := fmt.Fprintf(l, `{"op":"wait","id":"%s"}`+"\n", id); err != nil {
					c.t.Fatal(err)
				}
				return id, 0, 0, reads(l)
			},
			"used and idle": func(c *computer) (string, int, int, <-chan error) {
				g := c.live()
				if status, _, _, err := g.get(g.client(), "/"); status != 200 {
					c.t.Errorf("the use: %d, %v", status, err)
				}
				return g.id, 1, 200, reads(g.line)
			},
			"in the middle of a reply": func(c *computer) (string, int, int, <-chan error) {
				g := c.live()
				begun := make(chan struct{}, 1)
				c.service.does(half(begun))
				cut := make(chan error, 1)
				hc := g.client()
				go func() {
					_, _, _, err := g.get(hc, "/")
					cut <- err
				}()
				<-begun
				return g.id, 1, 0, cut
			},
		} {
			t.Run(fmt.Sprint(name, ", ", s), func(t *testing.T) {
				t.Parallel()
				c := started(t)
				id, uses, last, cut := begin(c)
				code, took := c.stop(s)
				if code != 0 || took > lastWords/2 {
					t.Errorf("exit %d after %v", code, took)
				}
				if r := c.server.row(id); r.state != "closed" || r.result != "exit" || r.uses != uses || r.status != last {
					t.Errorf("the server heard %s %q, %d uses, last %d, want exit, %d and %d", r.state, r.result, r.uses, r.status, uses, last)
				}
				if err := <-cut; err == nil {
					t.Error("the program's connection is still open")
				}
			})
		}
	}
}

// reads tells when l is closed.
func reads(l *line) <-chan error {
	over := make(chan error, 1)
	go func() {
		var err error
		for err == nil { // the answer to a wait may come first
			_, err = l.in.ReadByte()
		}
		over <- err
	}()
	return over
}

func TestAHelperWithNothingOpenEndsAtOnce(t *testing.T) {
	t.Parallel()
	c := started(t)
	g := c.live()
	g.end()
	eventually(t, "the server knows the end", func() bool { return c.server.row(g.id).state == "closed" })
	idle := c.dial()
	c.must(idle, keywire.Control{Op: "hello"})
	if code, took := c.stop(syscall.SIGTERM); code != 0 || took > lastWords/2 {
		t.Errorf("exit %d after %v", code, took)
	}
}

// A server that doesn't answer can't hold the helper longer than the service
// manager lets it.
func TestASilentServerDoesNotHoldTheEnd(t *testing.T) {
	t.Parallel()
	c := started(t)
	c.live()
	c.server.fallSilent()
	if code, took := c.stop(syscall.SIGTERM); code != 0 || took < lastWords || took >= 10*time.Second {
		t.Errorf("exit %d after %v, want %v of trying", code, took, lastWords)
	}
}

func TestASecondSignalEndsItAtOnce(t *testing.T) {
	t.Parallel()
	c := started(t)
	g := c.live()
	c.server.fallSilent()
	began := time.Now()
	if err := c.helper.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := <-reads(g.line); err == nil { // it is ending now
		t.Error("the connection is still open")
	}
	eventually(t, "the second signal", func() bool { return c.helper.Process.Signal(syscall.SIGTERM) != nil })
	if code := c.over(); code != -1 || time.Since(began) > lastWords/2 {
		t.Errorf("exit %d after %v", code, time.Since(began))
	}
}

// The server closed it, or never heard of it: there is nobody left to tell.
func TestAForgottenRequestDoesNotHoldTheEnd(t *testing.T) {
	t.Parallel()
	c := started(t)
	g := c.live()
	c.server.mu.Lock()
	delete(c.server.rows, g.id)
	c.server.mu.Unlock()
	if err := <-reads(c.opened(g)); err == nil {
		t.Error("the connection is still open")
	}
	if r := g.end(); r.Why != "gone" {
		t.Errorf("the end: %+v", r)
	}
	if code, took := c.stop(syscall.SIGTERM); code != 0 || took > lastWords/2 {
		t.Errorf("exit %d after %v", code, took)
	}
}

// opened is a connection for the program that says nothing.
func (c *computer) opened(g *live) *line {
	c.t.Helper()
	l := c.dial()
	if r := c.must(l, keywire.Control{Op: "open", ID: g.id}); !r.OK {
		c.t.Fatalf("open: %s", r.Why)
	}
	return l
}

// Go's HTTP client logs what a server sends behind its answer. The journal may
// be open to others, so nothing of it is written.
func TestWhatAServerSendsIsNotLogged(t *testing.T) {
	t.Parallel()
	c := started(t)
	c.server.mu.Lock()
	c.server.noise = "HTTP/1.1 200 " + theKey
	c.server.mu.Unlock()
	c.live().end()
	c.stop(syscall.SIGTERM) // it looks at what was said
}

func TestAKilledHelperComesBackAsTheSameWithoutTheKey(t *testing.T) {
	t.Parallel()
	c := started(t)
	hello := c.must(c.dial(), keywire.Control{Op: "hello"})
	words := c.words()
	g := c.live()
	if code, _ := c.stop(syscall.SIGKILL); code != -1 {
		t.Fatalf("exit %d", code)
	}
	if r, err := g.line.do(keywire.Control{Op: "end", ID: g.id}); err == nil {
		t.Errorf("the connection outlived the helper: %+v", r)
	}
	c.start()
	again := c.must(c.dial(), keywire.Control{Op: "hello"})
	if !again.Paired || again != hello || c.words() != words {
		t.Errorf("came back as %+v, was %+v", again, hello)
	}
	if r := c.must(c.dial(), keywire.Control{Op: "open", ID: g.id}); r.OK || r.Why != "closed" {
		t.Errorf("the old request opens: %+v", r)
	}
	c.noTraceOf(theKey, g.got.Pass)
	next := c.live()
	if status, _, _, err := next.get(next.client(), "/"); status != 200 {
		t.Errorf("the next request: %d, %v", status, err)
	}
	if next.got.Pass == g.got.Pass {
		t.Error("the old pass came back")
	}
}

// words runs the subcommand, as another account of the computer would.
func (c *computer) words() string {
	c.t.Helper()
	cmd := exec.CommandContext(c.t.Context(), program(c.t, "keyhelpertrial"), "words") //nolint:gosec // G204: the built program
	cmd.Env = []string{"CADENZA_KEYHELPER_TRIAL=" + c.dir}
	said, err := cmd.CombinedOutput()
	if err != nil {
		c.t.Fatalf("words: %v, %s", err, said)
	}
	return string(said)
}

func TestTheWordsAreThoseOfThePairing(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	c.start()
	r := c.must(c.dial(), keywire.Control{Op: "pair", Server: c.server.URL, Account: "o_1", Machine: "m_1"})
	pair, err := keywire.ParsePair([]byte(r.Statement))
	if err != nil {
		t.Fatal(err)
	}
	words := keywire.Words(pair)
	if said := c.words(); !strings.Contains(said, "User:     dana\n") || !strings.HasSuffix(said, "Words:    "+strings.Join(words[:], " ")+"\n") {
		t.Errorf("printed %q, want %q", said, words)
	}
}

// The strongest warning is signed again after a restart, also when the check
// says no now.
func TestTheWarningOutlivesARestart(t *testing.T) {
	t.Parallel()
	c := started(t)
	c.write("admin", "yes")
	first, _ := c.ask()
	first.Close()
	c.stop(syscall.SIGTERM)
	c.write("admin", "no")
	c.start()
	_, id := c.ask()
	if q, err := keywire.ParseRequest([]byte(c.server.row(id).request)); err != nil || q.Admin != keywire.AdminYes {
		t.Errorf("the next request says %q, %v", q.Admin, err)
	}
}

func TestAnotherUserGetsNoAnswer(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	c.write("allowed", fmt.Sprintf("dana %d", os.Getuid()+1))
	c.start()
	if r, err := c.dial().do(keywire.Control{Op: "hello"}); err == nil {
		t.Errorf("answered %+v", r)
	}
	if code, _ := c.stop(syscall.SIGTERM); code != 0 {
		t.Errorf("exit %d", code)
	}
}

func TestTheHelperDoesNotStart(t *testing.T) {
	t.Parallel()
	own := fmt.Sprint(os.Getuid())
	for want, spoil := range map[string]func(c *computer) error{
		"nobody may ask yet: run cadenza-keyhelper allow":   func(c *computer) error { return os.Remove(c.at("allowed")) },
		"neither root's nor the one of the user":            func(c *computer) error { return os.WriteFile(c.at("self"), []byte(own), 0o600) },
		"neither root's nor the one of the user who may as": func(c *computer) error { return os.WriteFile(c.at("self"), []byte("0"), 0o600) },
		"lock the memory":             func(*computer) error { return nil },
		"identity.key: damaged":       func(c *computer) error { return os.WriteFile(c.at("state/identity.key"), []byte("short"), 0o600) },
		"state/identity.key":          func(c *computer) error { return os.Remove(c.at("state")) },
		"expected integer":            func(c *computer) error { return os.WriteFile(c.at("allowed"), []byte("dana dana"), 0o600) },
		"operation on non-socket":     func(*computer) error { return nil },
		"socket is not a unix socket": (*computer).listensOnTheNetwork,
	} {
		c := newComputer(t)
		if err := spoil(c); err != nil {
			t.Fatal(err)
		}
		c.start(cmp.Or(startedWith[want], "ulimit -l 1024"))
		if code := c.over(); code != 1 || !strings.Contains(c.said.String(), want) {
			t.Errorf("exit %d, said %q, want %q", code, c.said, want)
		}
	}
}

// startedWith is the shell's line before a start that ends with this complaint.
var startedWith = map[string]string{"lock the memory": "ulimit -l 0", "operation on non-socket": "exec 3</dev/null"}

func (c *computer) listensOnTheNetwork() error {
	l, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // the cleanup closes it
	if err != nil {
		return err
	}
	c.socket.Close()
	c.socket = l.(*net.TCPListener)
	return nil
}

// A full disk: every write fails, as far as a user without root can make it so.
func TestAFullDiskKeepsNothingHalf(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	c.start()
	c.must(c.dial(), keywire.Control{Op: "hello"}) // the identity is on disk now
	c.stop(syscall.SIGTERM)
	c.start("ulimit -f 0")
	pair := keywire.Control{Op: "pair", Server: c.server.URL, Account: "o_1", Machine: "m_1"}
	if r := c.must(c.dial(), pair); r.OK || r.Why != "failed" {
		t.Errorf("pairing: %+v", r)
	}
	if r := c.must(c.dial(), keywire.Control{Op: "hello"}); r.Paired {
		t.Error("paired without a file")
	}
	c.stop(syscall.SIGTERM)
	c.start()
	c.pair()
	c.stop(syscall.SIGTERM)
	c.start("ulimit -f 0")
	if r := c.must(c.dial(), keywire.Control{Op: "ask", Profile: "npm"}); r.OK || r.Why != "admin" {
		t.Errorf("asking without a record of the warning: %+v", r)
	}
	c.stop(syscall.SIGTERM)
	c.start()
	c.live().end()
	files, err := os.ReadDir(c.at("state"))
	if err != nil || len(files) != 3 {
		t.Errorf("%d files are left, want the identity, the pairing and the warning; %v", len(files), err)
	}
}

// Nobody asks the server any more, so the key rests: four replies are cut, the
// fifth request never counts, and only new work runs once the server is back.
func TestTheKeyRestsWhileTheServerIsSilent(t *testing.T) {
	t.Parallel()
	c := started(t)
	g := c.live()
	begun := make(chan struct{}, 5)
	c.service.does(half(begun))
	var all sync.WaitGroup
	cut := make(chan error, 5)
	for range 4 {
		hc := g.client()
		all.Go(func() {
			_, _, _, err := g.get(hc, "/")
			cut <- err
		})
	}
	for range 4 {
		<-begun
	}
	hc := g.client()
	all.Go(func() {
		status, _, _, err := g.get(hc, "/")
		if status == http.StatusServiceUnavailable {
			err = errRefused
		}
		cut <- err
	})
	c.server.fallSilent()
	began := time.Now()
	for range 5 {
		if err := <-cut; err == nil {
			t.Error("a request went on")
		}
	}
	if took := time.Since(began); took > 4*time.Second {
		t.Errorf("cut after %v", took)
	}
	all.Wait()
	if n := len(c.service.requests()); n != 4 {
		t.Errorf("the service was asked %d times, want 4", n)
	}
	if status, _, _, err := g.get(g.client(), "/"); status != http.StatusServiceUnavailable {
		t.Errorf("new work without leave: %d, %v", status, err)
	}
	c.service.says(plainReply)
	c.server.speak()
	eventually(t, "the key works again", func() bool {
		status, _, _, _ := g.get(g.client(), "/")
		return status == http.StatusOK
	})
	if r := g.end(); r.Uses != 5 || r.Last != 200 || r.Why != "exit" {
		t.Errorf("the end: %+v, want 5 uses", r)
	}
}

func TestTheRecordedTalks(t *testing.T) {
	t.Parallel()
	for _, talk := range keytest.Talks() {
		t.Run(talk.Name, func(t *testing.T) {
			t.Parallel()
			c := newComputer(t)
			full := strings.Contains(talk.Given, "disk is full")
			c.start()
			switch {
			case strings.HasPrefix(talk.Given, "The helper is paired"):
				c.pair()
			case !strings.HasPrefix(talk.Given, "The helper belongs to nobody"):
				t.Fatalf("no such start here: %s", talk.Given)
			}
			c.must(c.dial(), keywire.Control{Op: "hello"})
			if full {
				c.stop(syscall.SIGTERM)
				c.start("ulimit -f 0")
			}
			v := keytest.Values{"server": c.server.URL, "account": "o_1", "machine": "m_1"}
			on := map[string]*line{}
			if err := talk.Replay(v, func(name string, m keywire.Control) keywire.Reply {
				if on[name] == nil {
					on[name] = c.dial()
				}
				r := c.must(on[name], m)
				if m.Op != "ask" || !r.OK {
					return r
				}
				c.server.take(r)
				switch talk.Name {
				case "refused":
					c.server.with(r.ID, func(row *row) { row.state, row.result = "closed", "refused" })
				case "agents turn out to be administrators":
					c.write("admin", "yes")
					fallthrough
				default:
					c.server.send(r.ID, theKey)
				}
				return r
			}); err != nil {
				t.Error(err)
			}
		})
	}
}

// part is one recorded story, played with the real helper.
type part struct {
	*live
	played *keytest.Server
}

func newPart(c *computer, story string) *part {
	c.t.Helper()
	g := &live{c: c}
	g.line, g.id = c.ask()
	key := sealed(c.t, c.server.row(g.id).request, theKey)
	c.server.mu.Lock()
	defer c.server.mu.Unlock()
	played := keytest.StoryNamed(story).Client().Server(keytest.Values{"id": g.id, "sealed": key, "sealed_2": key}, c.server.helper, keytest.WhoHelper)
	c.server.story = &recording{played: played}
	return &part{g, played}
}

// let lets one more check through to the story, once it says so many uses.
func (p *part) let(uses int) {
	s := p.c.server
	s.mu.Lock()
	defer s.mu.Unlock()
	s.story.let, s.story.uses = 1, uses
}

func (p *part) letLeft() int {
	p.c.server.mu.Lock()
	defer p.c.server.mu.Unlock()
	return p.c.server.story.let
}

// passes waits until the check that let is for went through.
func (p *part) passes() {
	p.c.t.Helper()
	eventually(p.c.t, "the check", func() bool { return p.letLeft() == 0 })
}

// wait lets one check through and gives what the program hears.
func (p *part) wait() keywire.Reply {
	p.c.t.Helper()
	p.let(0)
	p.got = p.c.must(p.line, keywire.Control{Op: "wait", ID: p.id})
	return p.got
}

func (p *part) use(times int) {
	p.c.t.Helper()
	for range times {
		if status, _, _, err := p.get(p.client(), "/"); status != http.StatusOK {
			p.c.t.Fatalf("a use: %d, %v", status, err)
		}
	}
}

// The helper's own calls in every recorded story, made by the real one. What a
// story says of others happens in between.
var stories = map[string]func(p *part) keywire.Reply{
	"a key, from pairing to the end": func(p *part) keywire.Reply {
		p.let(0)
		if _, err := fmt.Fprintf(p.line, `{"op":"wait","id":"%s"}`+"\n", p.id); err != nil {
			p.c.t.Fatal(err)
		}
		p.passes() // still waiting
		p.let(0)
		answer, err := p.line.in.ReadBytes('\n')
		if err != nil || json.Unmarshal(answer, &p.got) != nil {
			p.c.t.Fatalf("the wait: %v", err)
		}
		p.use(1)
		p.let(1)
		p.passes()
		p.use(2)
		return p.end()
	},
	"stopped during use": func(p *part) keywire.Reply {
		p.wait()
		p.use(1)
		p.let(1)
		p.passes()
		eventually(p.c.t, "the stop", func() bool { return !p.c.must(p.c.dial(), keywire.Control{Op: "open", ID: p.id}).OK })
		return p.end()
	},
	"refused": (*part).wait,
	"a warning that grows before the key is sent": (*part).wait,
	"what is not signed, or not there":            (*part).wait,
	"messages the server cannot read": func(p *part) keywire.Reply {
		p.let(0)
		if _, err := fmt.Fprintf(p.line, `{"op":"wait","id":"%s"}`+"\n", p.id); err != nil {
			p.c.t.Fatal(err)
		}
		p.passes()
		return keywire.Reply{}
	},
}

func TestTheRecordedStories(t *testing.T) {
	t.Parallel()
	for _, s := range keytest.Stories() {
		play := stories[s.Name]
		if !slices.ContainsFunc(s.Client().Steps, func(c keytest.Call) bool { return c.Who == keytest.WhoHelper }) {
			continue
		}
		if play == nil {
			t.Errorf("nobody plays %s", s.Name)
			continue
		}
		t.Run(s.Name, func(t *testing.T) {
			t.Parallel()
			p := newPart(started(t), s.Name)
			got := play(p)
			want := map[string]keywire.Reply{"a key, from pairing to the end": {Why: "exit", Uses: 3, Last: 200},
				"stopped during use": {Why: "stop", Uses: 1, Last: 200}, "refused": {Why: "refused"}, "what is not signed, or not there": {Why: "gone"}}[s.Name]
			if got.Why != want.Why || got.Uses != want.Uses || got.Last != want.Last {
				t.Errorf("the program hears %+v, want %+v", got, want)
			}
			var err error
			for range 100 { // the last call may still be on its way
				if err = p.played.Done(); err == nil {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Error(err)
		})
	}
}

// An agent runs as the same person in these tests, and still can't look inside.
func TestTheHelperIsShutToItsOwnUser(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || os.Getuid() == 0 {
		t.Skip("the system has no such mark, or root sees everything")
	}
	c := started(t)
	for _, name := range []string{"environ", "mem", "fd"} {
		f, err := os.Open(fmt.Sprintf("/proc/%d/%s", c.helper.Process.Pid, name))
		if err == nil {
			f.Close()
			t.Errorf("another program can open its %s", name)
		}
	}
}

// The program people would get: a folder in its environment leads it nowhere,
// and it has none of the stand-ins.
func TestTheProgramForPeopleHasNoStandIns(t *testing.T) {
	t.Parallel()
	c := newComputer(t)
	path := program(t, "")
	b, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(b), "CADENZA_KEYHELPER_TRIAL") || strings.Contains(string(b), "keyhelper/keytest") {
		t.Errorf("it knows the folder of a trial or the stand-ins; %v", err)
	}
	if os.Getuid() == 0 {
		t.Skip("never as root")
	}
	if _, err := os.Stat("/etc/cadenza-keyhelper"); err == nil {
		t.Skip("a helper is installed here")
	}
	for args, want := range map[string]string{
		"serve": "nobody may ask yet", "recheck": "only root", "allow root": "only root", "reset": "only root", "remove": "only root",
		"words": "isn't paired yet",
	} {
		cmd := exec.CommandContext(t.Context(), path, strings.Fields(args)...)
		cmd.Env = []string{"CADENZA_KEYHELPER_TRIAL=" + c.dir}
		said, err := cmd.CombinedOutput()
		if err == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(string(said), want) {
			t.Errorf("%s: %v, said %q, want %q", args, err, said, want)
		}
	}
}
