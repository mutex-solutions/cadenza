//go:build unix

package keys

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// probeVar makes this test's own program the one that is run with a key. It
// does what the test tells it, over a socket beside it.
const probeVar = "CADENZA_KEYS_PROBE"

const probeSocket = "probe.sock"

// asks is one thing the program with the pass is to do.
type asks struct {
	Method, URL string
	Header      http.Header
	Pass        string // in place of its own
	Raw         string // goes to the proxy as it is instead; $PASS is the pass
	Env, Exit   bool
}

// gets is what came of it. Whole says that the reply came to its end.
type gets struct {
	Status int
	Header http.Header
	Body   string
	Whole  bool
	Err    string
	Env    []string
}

// runProbe is the program with the pass.
func runProbe(string) int {
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", probeSocket)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 9
	}
	exit := make(chan struct{})
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				var a asks
				if json.NewDecoder(c).Decode(&a) != nil {
					return
				}
				if a.Exit {
					close(exit)
					return
				}
				_ = json.NewEncoder(c).Encode(a.do())
			}()
		}
	}()
	look := time.NewTicker(time.Second)
	defer look.Stop()
	for {
		select {
		case <-exit:
			l.Close()
			return 0
		case <-look.C:
			if _, err := os.Stat(probeSocket); err != nil {
				return 9 // the test is over, and whoever started this was killed
			}
		}
	}
}

// here reaches this computer only: where a rule is broken, a test must not
// reach the real service either.
func here(ctx context.Context, network, at string) (net.Conn, error) {
	if host, _, err := net.SplitHostPort(at); err != nil || host != "127.0.0.1" {
		return nil, fmt.Errorf("%s is not this computer", at)
	}
	return (&net.Dialer{}).DialContext(ctx, network, at)
}

func (a asks) do() gets {
	pass := os.Getenv("NPM_TOKEN")
	if a.Env {
		return gets{Env: os.Environ()}
	}
	if a.Raw != "" {
		return raw(strings.ReplaceAll(a.Raw, "$PASS", pass))
	}
	if a.Pass != "" {
		pass = a.Pass
	}
	q, err := http.NewRequest(a.Method, a.URL, nil) //nolint:noctx // the client has a limit
	if err != nil {
		return gets{Err: err.Error()}
	}
	q.Header.Set("Authorization", "Bearer "+pass)
	for name, values := range a.Header {
		q.Header[name] = values
	}
	hc := &http.Client{Timeout: patience, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: here, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := hc.Do(q)
	if err != nil {
		return gets{Err: err.Error()}
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	g := gets{Status: r.StatusCode, Header: r.Header, Body: string(b), Whole: err == nil}
	if err != nil {
		g.Err = err.Error()
	}
	return g
}

// raw speaks to the proxy itself.
func raw(text string) gets {
	at, err := url.Parse(os.Getenv("HTTPS_PROXY"))
	if err != nil {
		return gets{Err: err.Error()}
	}
	c, err := net.Dial("tcp", at.Host) //nolint:noctx,gosec // it has a deadline
	if err != nil {
		return gets{Err: err.Error()}
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := io.WriteString(c, text); err != nil {
		return gets{Err: err.Error()}
	}
	r, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		return gets{Err: err.Error()}
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return gets{Status: r.StatusCode, Body: string(b)}
}

// work asks for a key for this program, has the person send one, and gives
// back the running program.
func (c *computer) work(d *device) *use {
	c.Helper()
	return c.answered(d, c.asks())
}

// answered has the person send the key. One that takes more than two seconds
// to the helper, as on a computer that stood still, isn't used: the person
// is asked again.
func (c *computer) answered(d *device, u *use) *use {
	c.Helper()
	d.send(u.id)
	for range 2 {
		if !u.lost() {
			break
		}
		c.Logf("%s came too late to the helper", u.id)
		c.exec(`UPDATE key_helpers SET unanswered = 0, retry_at = 0`)
		u = c.asks()
		d.send(u.id)
	}
	u.runs()
	return u
}

// lost waits until the program runs or the command ends, and says whether the
// key came too late.
func (u *use) lost() (late bool) {
	u.c.Helper()
	u.c.eventually("the program runs, or the command ends", func() bool {
		select {
		case <-u.done:
			late = strings.Contains(u.text(), "no key: lost, ask again")
			return true
		default:
		}
		_, err := os.Stat(u.c.in("work/" + probeSocket)) //nolint:gosec // the test's own folder
		return err == nil
	})
	return late
}

// asks asks for a key for the program the test plays.
func (c *computer) asks() *use {
	c.Helper()
	return c.use(probe()...)
}

func (c *computer) asksWithout() *use {
	c.Helper()
	_ = os.Remove(c.in("work/" + probeSocket)) //nolint:gosec // the test's own folder
	return c.useWithout(probe()...)
}

func probe() []string { return []string{"env", probeVar + "=1", os.Args[0]} }

func (u *use) runs() {
	u.c.Helper()
	u.c.eventually("the program runs", func() bool {
		select {
		case <-u.done:
			u.c.Fatalf("the command ended: %s, %s", u.text(), u.printed())
		default:
		}
		_, err := os.Stat(u.c.in("work/" + probeSocket)) //nolint:gosec // the test's own folder
		return err == nil
	})
}

// tell has the program do something.
func (u *use) tell(a asks) (g gets) {
	conn, err := net.Dial("unix", u.c.in("work/"+probeSocket)) //nolint:noctx,gosec // it has a deadline
	if err != nil {
		return gets{Err: err.Error()}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * patience))
	if err := errors.Join(json.NewEncoder(conn).Encode(a), json.NewDecoder(conn).Decode(&g)); err != nil { //nolint:gosec // to the test's own program
		g.Err = err.Error()
	}
	// What a program with the pass sees is looked through for the key as well.
	b, _ := json.Marshal(g)
	u.c.front.keep("the program ", b)
	return g
}

func (u *use) get() gets {
	return u.tell(asks{Method: http.MethodGet, URL: registryURL + "/" + packageName})
}

// reads fails the test unless the key works.
func (u *use) reads() {
	u.c.Helper()
	if g := u.get(); g.Status != http.StatusOK || !strings.Contains(g.Body, `"latest":"1.0.0"`) {
		u.c.Fatalf("the package: %+v", g)
	}
}

// exit ends the program.
func (u *use) exit() {
	u.c.Helper()
	conn, err := net.Dial("unix", u.c.in("work/"+probeSocket)) //nolint:noctx,gosec // closed at once
	if err != nil {
		u.c.Fatal(err)
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(asks{Exit: true}); err != nil { //nolint:gosec // to the test's own program
		u.c.Fatal(err)
	}
}

// pass is what the program has instead of the key.
func (u *use) pass() string {
	u.c.Helper()
	for _, line := range u.tell(asks{Env: true}).Env {
		if p, ok := strings.CutPrefix(line, "NPM_TOKEN="); ok {
			return p
		}
	}
	u.c.Fatal("the program has no pass")
	return ""
}

// installed says whether a program is here and starts.
func installed(name string, args ...string) bool {
	path, err := exec.LookPath(name)
	return err == nil && exec.Command(path, args...).Run() == nil //nolint:noctx // it ends by itself
}

func (g gets) has(text string) bool {
	b, _ := json.Marshal(g)
	return bytes.Contains(b, []byte(text))
}

// A test that fails half way kills the command, and nobody ends its program.
func TestTheProgramEndsWithItsFolder(t *testing.T) {
	dir, err := os.MkdirTemp("", "kw-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	cmd := exec.Command(os.Args[0]) //nolint:noctx,gosec // this program; the cleanup ends it
	cmd.Dir, cmd.Env = dir, append(os.Environ(), probeVar+"=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	over := make(chan struct{})
	go func() { defer close(over); _ = cmd.Wait() }()
	defer func() { _ = cmd.Process.Kill(); <-over }()
	for began := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, probeSocket)); err == nil {
			break
		}
		if time.Since(began) > patience {
			t.Fatal("the program doesn't listen")
		}
	}
	os.RemoveAll(dir)
	select {
	case <-over:
	case <-time.After(5 * time.Second):
		t.Error("the program goes on without its folder")
	}
}
