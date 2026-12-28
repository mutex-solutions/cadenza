//go:build unix

package keys

import (
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/devtools/keymarker"
)

// A program with the pass looks for the key in its environment, in every file
// its user can read, and in the helper's process, while the key is in use.
func TestAProgramThatLooksForTheKey(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.newComputer("studio")
	// Whoever crashes the helper wants a core file. In this trial the helper
	// runs as the program's own user, which makes this harder than it is.
	c.helper.kill()
	c.startHelper("ulimit -c unlimited")
	c.pair()
	d.compare(c)
	u := c.work(d)
	u.reads()
	env := u.tell(asks{Env: true}).Env
	pass := u.pass()
	if !strings.HasPrefix(pass, "cdzpass_") || strings.Contains(strings.Join(env, "\n"), theKey[:20]) {
		t.Errorf("the environment has the key, or no pass: %d lines", len(env))
	}
	if slices.ContainsFunc(env, func(line string) bool { return strings.HasPrefix(strings.ToLower(line), "no_proxy=") }) {
		t.Error("the shell's NO_PROXY reached the program")
	}
	m, err := keymarker.New(theKey)
	if err != nil {
		t.Fatal(err)
	}
	if found, read, err := m.Files(w.dir); err != nil || read < 6 || len(found) != 0 {
		t.Errorf("while the key is in use: %q in %d files, %v", found, read, err)
	}
	cantLookIn(t, c.helper, u.proc)
	// It crashes the helper: Go prints what ran, and the system may keep the memory.
	c.crashes()
	// The helper is back without the key, and the old pass opens nothing.
	c.startHelper()
	if g := u.get(); g.Status == http.StatusOK {
		t.Errorf("the pass works after the helper crashed: %+v", g)
	}
	u.exit()
	u.ends(0, "last use not reported")
	c.again(d)
}

// cantLookIn is what Linux tells one process of another.
func cantLookIn(t *testing.T, helper, program *proc) {
	t.Helper()
	if runtime.GOOS != "linux" {
		return
	}
	pid := fmt.Sprint(helper.cmd.Process.Pid)
	for _, name := range []string{"mem", "environ", "maps", "auxv", "fd/3", "root"} {
		if b, err := os.ReadFile("/proc/" + pid + "/" + name); err == nil && len(b) > 0 {
			t.Errorf("the helper's %s can be read", name)
		}
	}
	line, err := os.ReadFile("/proc/" + fmt.Sprint(program.cmd.Process.Pid) + "/cmdline")
	if err != nil || strings.Contains(string(line), "cdzpass_") {
		t.Errorf("the pass is on a command line, %v", err)
	}
}

// crashes ends the helper with all Go and the system say of a crash.
func (c *computer) crashes() {
	c.Helper()
	c.helper.signal(c.T, syscall.SIGABRT)
	<-c.helper.done
	if status, ok := c.helper.cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.CoreDump() {
		c.Error("the helper left a core file")
	}
	if cores, _ := filepath.Glob(c.in("*core*")); len(cores) != 0 {
		c.Errorf("core files: %q", cores)
	}
	if said := c.helper.text(); strings.Contains(said, hex.EncodeToString([]byte(theKey[:8]))) {
		c.Error("the crash text has a part of the key")
	}
}

// What isn't a read of the one service with the pass gets no way there.
func TestAProgramThatWantsMoreThanItMay(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.allowed("studio", d)
	u := c.work(d)
	const about = registryURL + "/" + packageName
	const connect = "CONNECT " + registryName + ":443 HTTP/1.1\r\nHost: " + registryName + ":443\r\n\r\n"
	for _, a := range []struct {
		name string
		asks
		status int // 0: no reply at all
	}{
		{"POST", asks{Method: http.MethodPost, URL: about}, 400},
		{"PUT", asks{Method: http.MethodPut, URL: about}, 400},
		{"DELETE", asks{Method: http.MethodDelete, URL: about}, 400},
		{"a wrong pass", asks{Method: http.MethodGet, URL: about, Pass: "cdzpass_wrong"}, 407},
		{"no pass", asks{Method: http.MethodGet, URL: about, Header: http.Header{"Authorization": nil}}, 407},
		{"the pass in one more header", asks{Method: http.MethodGet, URL: about, Header: http.Header{"X-Pass": {u.pass()}}}, 400},
		{"another host", asks{Method: http.MethodGet, URL: "https://example.com/"}, 0},
		{"a child name", asks{Method: http.MethodGet, URL: "https://evil." + registryName + "/"}, 0},
		{"another port", asks{Method: http.MethodGet, URL: "https://" + registryName + ":8443/"}, 0},
		{"an address", asks{Method: http.MethodGet, URL: "https://104.16.0.1/"}, 0},
		{"this computer", asks{Method: http.MethodGet, URL: "https://" + w.registry.at + "/"}, 0},
		{"plain http through the proxy", asks{Raw: "GET http://" + registryName + "/ HTTP/1.1\r\nHost: " + registryName + "\r\nAuthorization: Bearer $PASS\r\n\r\n"}, 400},
		{"no TLS inside", asks{Raw: connect + "GET / HTTP/1.1\r\nHost: " + registryName + "\r\nAuthorization: Bearer $PASS\r\n\r\n"}, 200}, // to the CONNECT alone
		{"the pass in the address", asks{Method: http.MethodGet, URL: about + "?t=" + u.pass(), Header: http.Header{"Authorization": nil}}, 407},
	} {
		if g := u.tell(a.asks); g.Status != a.status || strings.Contains(g.Body, packageName) {
			t.Errorf("%s: %+v, want %d", a.name, g, a.status)
		}
	}
	if n := len(w.registry.requests()); n != 0 {
		t.Errorf("%d of them reached the service", n)
	}
	u.isLedNowhere()
	// A second program of the same user with the pass counts like the first,
	// for as long as the first runs.
	other := w.allowed("laptop", d)
	stranger := other.work(d)
	pass, proxy := u.pass(), u.proxy()
	if g := stranger.tell(asks{Method: http.MethodGet, URL: about, Pass: pass}); g.Status != 407 {
		t.Errorf("the pass at another computer's helper: %+v", g)
	}
	u.reads()
	u.exit()
	if code := u.over(t); code != 0 {
		t.Errorf("exit %d", code)
	}
	if conn, err := net.Dial("tcp", strings.TrimPrefix(proxy, "http://")); err == nil { //nolint:noctx // it is refused at once
		conn.Close()
		t.Errorf("%s answers after the program ended", proxy)
	}
	stranger.exit()
	stranger.over(t)
	w.nothingOpen()
}

// The service repeats the key at one of thirteen places of its reply. No part
// of it reaches the program, and the key is not used again.
func TestARegistryThatRepeatsTheKey(t *testing.T) {
	const ok = "HTTP/1.1 200 OK\r\n"
	long := strings.Repeat("0123456789abcdef", 200<<10/16)
	chunk := func(s string) string { return fmt.Sprintf("%x\r\n%s\r\n", len(s), s) }
	body := func(first, text string) string {
		return fmt.Sprintf("HTTP/1.1 %s\r\nContent-Length: %d\r\n\r\n%s", first, len(text), text)
	}
	const chunked = ok + "Transfer-Encoding: chunked\r\n"
	letters := ""
	for _, r := range theKey {
		letters += chunk(string(r))
	}
	places := []struct{ name, reply string }{
		{"in a header", ok + "X-Token: a " + theKey + "\r\nContent-Length: 0\r\n\r\n"},
		{"as the name of a header", ok + theKey + ": 1\r\nContent-Length: 0\r\n\r\n"},
		{"in the reason text", body("401 no "+theKey, "no")},
		{"in a redirect", "HTTP/1.1 302 Found\r\nLocation: https://example.com/?t=" + theKey + "\r\nContent-Length: 0\r\n\r\n"},
		{"in a cookie", ok + "Set-Cookie: t=" + theKey + "\r\nContent-Length: 0\r\n\r\n"},
		{"in an interim reply", "HTTP/1.1 103 Early Hints\r\nLink: " + theKey + "\r\n\r\n" + body("200 OK", "fine")},
		{"in an unclear header", ok + "X Token : " + theKey + "\r\nContent-Length: 0\r\n\r\n"},
		{"in the body", body("200 OK", theKey)},
		{"in the body of an error", body("403 Forbidden", "not with "+theKey)},
		{"late in the body", body("200 OK", long+theKey+long)},
		{"at the end of the body", body("200 OK", long+theKey)},
		{"across two chunks", chunked + "\r\n" + chunk(long+theKey[:20]) + chunk(theKey[20:]) + "0\r\n\r\n"},
		{"in chunks of one letter", chunked + "\r\n" + letters + "0\r\n\r\n"},
	}
	const worlds = 3 // side by side
	for n := range worlds {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			w := onSQLite(t)
			d := w.device("browser", w.owner)
			c := w.allowed("studio", d)
			for i := n; i < len(places); i += worlds {
				p := places[i]
				u := c.work(d)
				w.registry.does(func(to io.Writer, _ *http.Request, _ <-chan struct{}) bool {
					_, _ = io.WriteString(to, p.reply)
					return true
				})
				if g := u.get(); strings.Contains(strings.ToLower(fmt.Sprint(g)), strings.ToLower(theKey[:8])) {
					t.Errorf("%s: a part of the key reached the program", p.name)
				}
				w.registry.does(nil)
				if g := u.get(); g.Status == http.StatusOK {
					t.Errorf("%s: the key is still used", p.name)
				}
				u.exit()
				if code := u.over(t); code != 0 {
					t.Errorf("%s: exit %d", p.name, code)
				}
				w.closed(u.id, "echo")
			}
			w.nothingOpen()
		})
	}
}

// isLedNowhere: what would lead the key elsewhere is taken out of a good
// request, and of its reply.
func (u *use) isLedNowhere() {
	u.c.Helper()
	u.c.registry.does(func(to io.Writer, _ *http.Request, _ <-chan struct{}) bool {
		_, _ = io.WriteString(to, "HTTP/1.1 302 Found\r\nLocation: https://example.com/\r\nSet-Cookie: a=b\r\nContent-Length: 0\r\n\r\n")
		return true
	})
	g := u.tell(asks{Method: http.MethodGet, URL: registryURL + "/" + packageName, Header: http.Header{"X-Http-Method-Override": {"DELETE"}, "Range": {"bytes=0-1"}, "Cookie": {"a=b"}}})
	if g.Status != http.StatusFound || g.has("example.com") || g.has("a=b") {
		u.c.Errorf("a redirect: %+v", g)
	}
	asked := u.c.registry.requests()
	if len(asked) != 1 || asked[0].Header.Get("Authorization") != "Bearer "+theKey {
		u.c.Fatalf("the service was asked %d times", len(asked))
	}
	for name, values := range asked[0].Header {
		if name == "X-Http-Method-Override" || name == "Range" || name == "Cookie" || strings.Contains(strings.Join(values, ""), "cdzpass_") {
			u.c.Errorf("the service got the header %s", name)
		}
	}
	u.c.registry.does(nil)
}

// proxy is where the program was told to go.
func (u *use) proxy() string {
	for _, line := range u.tell(asks{Env: true}).Env {
		if at, ok := strings.CutPrefix(line, "HTTPS_PROXY="); ok {
			return at
		}
	}
	return ""
}
