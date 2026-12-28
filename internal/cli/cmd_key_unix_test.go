//go:build unix

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// useSh runs a shell script with the key.
func useSh(script string) []string { return []string{"use", "npm", "--", "sh", "-c", script} }

func TestKeyUsePlaysTheTalkAndTheStory(t *testing.T) {
	left := certFolder(t)
	v, id := exampleValues(), keytest.NewIdentity(1)
	talk := keytest.TalkNamed("a key, from asking to the end")
	ended := false
	talk.Steps = slices.DeleteFunc(slices.Clone(talk.Steps), func(s struct {
		On   string         `json:"on"`
		Send map[string]any `json:"send"`
		Get  map[string]any `json:"get"`
	}) bool {
		again := s.On == "program" && s.Send["op"] == "end" && ended
		ended = ended || s.On == "program" && s.Send["op"] == "end"
		return again || s.On != "program" && s.On != "adapter"
	})
	talk.Steps[1].Send["says_agent"] = "claude-code" // this session's name
	helper := talk.Helper(v)
	helper.OnOpen = func(_ context.Context, _ string, c net.Conn) error {
		_, _ = io.WriteString(c, "from the helper")
		return c.Close()
	}
	server := sessionSteps("$request", "key-context", "key-ask").Server(v, id.Public())
	handlerAt(t, helper)
	h := newKeyHome(t, server)
	// The program says what it got, and ends once its connection was served.
	fromProgram, toTest := io.Pipe()
	toProgram, fromTest := io.Pipe()
	h.Stdout, h.Stdin = toTest, toProgram
	got := make(chan string, 1)
	go func() {
		defer fromTest.Close()
		line, _ := bufio.NewReader(fromProgram).ReadString('\n')
		pass, addr, _ := strings.Cut(strings.TrimSpace(line), " http://")
		c, err := net.Dial("tcp", addr)
		if err != nil {
			got <- err.Error()
			return
		}
		b, _ := io.ReadAll(c)
		got <- pass + " " + string(b)
	}()
	code := h.key(t, "use", "npm", "--task", "Release shop-app", "--why", "read private packages", "--", "sh", "-c", `echo "$NPM_TOKEN $HTTPS_PROXY"; cat`)
	toTest.Close() // also when no program ran
	if s := <-got; code != 0 || s != v["pass"].(string)+" from the helper" {
		t.Errorf("exit %d, %q: %s", code, s, &h.errOut)
	}
	if err := errors.Join(helper.Done(), server.Done()); err != nil {
		t.Error(err)
	}
	if h.errOut.String() != keyWaits+"key not used\n" || left() != 0 {
		t.Errorf("said %q, %d folders left", &h.errOut, left())
	}
}

// The strongest warning anybody gave is said once, before the program runs:
// the helper's fresh look, its signed request, or the server's record.
func TestKeyUseWarns(t *testing.T) {
	const yes = "warning: agents on this computer run as an administrator and can take the key\n"
	const unknown = "warning: Cadenza could not check this computer; an agent may be able to take the key\n"
	for _, c := range []struct {
		hello, signed, warned keywire.Admin
		want                  string
	}{
		{"no", "no", "no", ""}, {"unknown", "no", "no", unknown}, {"no", "unknown", "no", unknown}, {"no", "no", "unknown", unknown},
		{"yes", "no", "no", yes}, {"no", "yes", "no", yes}, {"no", "no", "yes", yes}, {"unknown", "yes", "unknown", yes},
		{"", "no", "no", unknown}, {"no", "no", "maybe", unknown},
	} {
		certFolder(t)
		helper := aHelper()
		helper.say["hello"] = keywire.Reply{OK: true, Paired: true, Admin: c.hello}
		ask := helper.say["ask"]
		ask.Request = signedWith(t, c.signed)
		helper.say["ask"] = ask
		handlerAt(t, helper)
		h := newKeyHome(t, stateServer("waiting", c.warned))
		if code := h.key(t, useSh("echo runs >&2")...); code != 0 || h.errOut.String() != c.want+keyWaits+"runs\nkey not used\n" {
			t.Errorf("%+v: exit %d, %q", c, code, &h.errOut)
		}
	}
	helper := aHelper()
	ask := helper.say["ask"]
	ask.Request = strings.Replace(ask.Request, `"v":1`, `"v":2`, 1)
	helper.say["ask"] = ask
	handlerAt(t, helper)
	h := newKeyHome(t, stateServer("waiting", "no"))
	if h.key(t, useSh("true")...); !strings.HasPrefix(h.errOut.String(), unknown) {
		t.Errorf("a request of a later version: %q", &h.errOut)
	}
}

// program is a script that leaves a file when it runs.
func program(t *testing.T) (args []string, ran func() bool) {
	file := filepath.Join(t.TempDir(), "ran")
	return useSh("touch " + file), func() bool {
		_, err := os.Stat(file)
		return err == nil
	}
}

func TestWithoutAKeyTheProgramDoesNotRun(t *testing.T) {
	const changed = "the warning about this computer changed, ask again"
	for why, want := range map[string]string{"refused": "refused", "expired": "expired", "deadline": "expired", "stop": "stopped", "cancelled": "stopped",
		"admin": changed, "lost": keyLost, "gone": keyLost, "replaced": keyLost, "clock": keyLost, "closed": keyLost, "never_heard_of": keyLost, "": keyLost} {
		left := certFolder(t)
		helper := aHelper()
		helper.say["wait"] = keywire.Reply{Why: why} // none at all for the empty one
		handlerAt(t, helper)
		h := newKeyHome(t, stateServer("waiting", "no"))
		args, ran := program(t)
		if code := h.key(t, args...); code != spec.ExitNotAllowed || h.errOut.String() != keyWaits+"no key: "+want+"\n" || h.out.Len() != 0 || ran() || left() != 0 {
			t.Errorf("%s: exit %d, %q, ran %t", why, code, &h.errOut, ran())
		}
		helper.left(t)
	}
}

func TestKeyUseWithoutAnAsk(t *testing.T) {
	for about, c := range map[string]struct {
		why    string
		server roundTrip
		code   int
		want   string
	}{
		"not paired":        {"not_paired", stateServer("waiting", "no"), 1, "`cadenza key pair`"},
		"busy":              {"busy", stateServer("waiting", "no"), 1, "at most eleven minutes"},
		"a full disk":       {"admin", stateServer("waiting", "no"), 1, "disk is full"},
		"no clock":          {"clock", stateServer("waiting", "no"), 1, "clock"},
		"refused words":     {"failed", stateServer("waiting", "no"), 1, "--task, --why and --agent-name"},
		"blocked":           {"", refusing(http.StatusConflict, "conflict", kernel.ReasonBlocked), 1, "do as it says"},
		"too many":          {"", refusing(http.StatusTooManyRequests, "rate_limited", kernel.ReasonTooMany), 1, "do as it says"},
		"switched off":      {"", refusing(http.StatusNotFound, "not_found", ""), 3, "The server says no"},
		"no answer at all":  {"", losing(9, stateServer("waiting", "no")), 5, "error: "},
		"server is no more": {"", func(*http.Request) (*http.Response, error) { return nil, errors.New("no route") }, 5, "error: "},
	} {
		helper := aHelper()
		if c.why != "" {
			helper.say["ask"] = keywire.Reply{Why: c.why}
		}
		handlerAt(t, helper)
		h := newKeyHome(t, c.server)
		args, ran := program(t)
		if code := h.key(t, args...); code != c.code || !strings.Contains(h.errOut.String(), c.want) || ran() || slices.Contains(helper.ops(), "wait") {
			t.Errorf("%s: exit %d, %q, ran %t, the helper heard %q", about, code, &h.errOut, ran(), helper.ops())
		}
		if !strings.Contains(keyHelp, "1, 3 or 5 after") || !slices.Contains([]int{1, 3, 5}, c.code) {
			t.Errorf("%s: help doesn't name exit %d", about, c.code)
		}
		if about == "server is no more" && len(helper.ops()) != 0 {
			t.Errorf("%s: the helper was asked all the same: %q", about, helper.ops())
		}
		if n := len(h.called("/api/v1/key-requests")); about != "no answer at all" && n > 1 {
			t.Errorf("%s: a refused request was sent %d times", about, n)
		}
		helper.left(t)
	}
}

func TestKeyUseSendsALostRequestAgain(t *testing.T) {
	certFolder(t)
	helper := aHelper()
	handlerAt(t, helper)
	h := newKeyHome(t, losing(2, stateServer("waiting", "no")))
	code, sent := h.key(t, useSh("true")...), h.called("/api/v1/key-requests")
	if code != 0 || len(sent) != 3 || sent[0] != sent[1] || sent[1] != sent[2] {
		t.Errorf("exit %d, sent %q", code, sent)
	}
	if ops := helper.ops(); !slices.Equal(ops, []string{"hello", "ask", "wait", "end"}) {
		t.Errorf("the helper was asked %q", ops)
	}
}

func TestKeyUseSaysHowOften(t *testing.T) {
	for want, end := range map[string]keywire.Reply{
		"key not used":                              {OK: true, Why: "exit"},
		"key used 1 time, last reply 404":           {OK: true, Why: "exit", Uses: 1, Last: 404},
		"stopped, key used 3 times, last reply 200": {OK: true, Why: "stop", Uses: 3, Last: 200},
		"key used 2 times, last reply missing":      {OK: true, Why: "echo", Uses: 2},
		"stopped, key not used":                     {OK: true, Why: "stop"},
		"last use not reported":                     {Why: "closed"},
	} {
		certFolder(t)
		helper := aHelper()
		helper.say["end"] = end
		handlerAt(t, helper)
		h := newKeyHome(t, stateServer("waiting", "no"))
		if code := h.key(t, useSh("exit 0")...); code != 0 || h.errOut.String() != keyWaits+want+"\n" {
			t.Errorf("%s: exit %d, %q", want, code, &h.errOut)
		}
		helper.left(t)
	}
	certFolder(t)
	helper := aHelper()
	helper.say["end"] = keywire.Reply{OK: true, Uses: -1}
	handlerAt(t, helper)
	h := newKeyHome(t, stateServer("waiting", "no"))
	h.JSON = true
	if h.key(t, useSh("true")...); h.errOut.String() != `{"notice":"`+strings.TrimSpace(keyWaits)+`"}`+"\n"+`{"notice":"last use not reported"}`+"\n" {
		t.Errorf("as JSON: %q", &h.errOut)
	}
}

func TestKeyUseEndsAsTheProgramDid(t *testing.T) {
	for script, want := range map[string]int{"exit 0": 0, "exit 7": 7, "kill -KILL $$": keySignalled + int(syscall.SIGKILL)} {
		certFolder(t)
		handlerAt(t, aHelper())
		h := newKeyHome(t, stateServer("waiting", "no"))
		if code := h.key(t, useSh(script)...); code != want || h.errOut.String() != keyWaits+"key not used\n" {
			t.Errorf("%s: exit %d, want %d: %q", script, code, want, &h.errOut)
		}
	}
}

// The program gets the shell's environment and what the key needs, and the
// pass goes nowhere else.
func TestKeyUseGivesTheProgramItsEnvironment(t *testing.T) {
	certFolder(t)
	t.Setenv("NO_PROXY", "*")
	t.Setenv("CADENZA_TEST_SHELL", "of the shell,\nalso over two lines") // as a function bash exports
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("waiting", "no"))
	if code := h.key(t, "use", "npm", "--", "env"); code != 0 {
		t.Fatalf("exit %d: %s", code, &h.errOut)
	}
	added := "\n" + h.out.String()
	for _, line := range os.Environ() { // a value may have several lines
		added = strings.Replace(added, "\n"+line+"\n", "\n", 1)
	}
	env := map[string]string{}
	for line := range strings.Lines(added[1:]) {
		name, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		env[name] = value
	}
	pass := exampleValues()["pass"].(string)
	want := []string{"CURL_CA_BUNDLE", "HTTPS_PROXY", "NODE_EXTRA_CA_CERTS", "NODE_OPTIONS", "NPM_TOKEN", "SSL_CERT_FILE", "https_proxy", "npm_config_//registry.npmjs.org/:_authToken",
		"npm_config_cafile", "npm_config_https_proxy", "npm_config_ignore_scripts", "npm_config_maxsockets", "npm_config_noproxy"}
	if got := slices.Sorted(maps.Keys(env)); !slices.Equal(got, want) || env["NPM_TOKEN"] != pass {
		t.Errorf("the program got %q", got)
	}
	for _, line := range os.Environ() {
		if strings.Contains(line, pass) {
			t.Error("the pass is in this process's own environment")
		}
	}
	if strings.Contains(h.errOut.String(), "cdzpass_") {
		t.Errorf("the pass is on the screen: %q", &h.errOut)
	}
}

// Whatever goes wrong once the key is there ends the request, leaves nothing
// behind and shows no pass.
func TestKeyUseThatCannotStart(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "broken")
	if err := os.WriteFile(broken, []byte("#!/no/such/interpreter\n"), 0o700); err != nil { //nolint:gosec // G306: a program
		t.Fatal(err)
	}
	for about, change := range map[string]func(r *keywire.Reply){
		"the program":    func(*keywire.Reply) {},
		"no pass":        func(r *keywire.Reply) { r.Pass = "" },
		"no certificate": func(r *keywire.Reply) { r.Issuer = r.Pass },
		"a broken pass":  func(r *keywire.Reply) { r.Pass += "\x00" },
	} {
		left := certFolder(t)
		helper := aHelper()
		wait := helper.say["wait"]
		change(&wait)
		helper.say["wait"] = wait
		handlerAt(t, helper)
		h := newKeyHome(t, stateServer("waiting", "no"))
		args, ran := program(t)
		if about == "the program" {
			args = []string{"use", "npm", "--", broken}
		}
		code := h.key(t, args...)
		if said := h.errOut.String(); code == 0 || ran() || !strings.HasPrefix(said, keyWaits+"key not used\nerror: ") || strings.Contains(said, "cdzpass_") || left() != 0 {
			t.Errorf("%s: exit %d, %q, ran %t, %d folders left", about, code, said, ran(), left())
		}
		if ops := helper.ops(); ops[len(ops)-1] != "end" {
			t.Errorf("%s: the helper heard %q", about, ops)
		}
		helper.left(t)
	}
}

// The file Node runs first is beside the command's folder and names the pass
// without holding it. What comes into the command's folder after a signal
// removed it is gone at the end too, and the file for Node is all that stays.
func TestTheFolderOfAKeyHoldsNoPassAndGoes(t *testing.T) {
	keepAlive(syscall.SIGTERM)
	left := certFolder(t)
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("waiting", "no"))
	code := h.key(t, useSh(`trap "" TERM; d=$(dirname "$SSL_CERT_FILE"); cat "$d"/* "$d"/../*.cjs; ls -l "$d" "$d/.."; kill -TERM $PPID
		n=0; while [ -d "$d" ] && [ $n -lt 40 ]; do sleep 0.1; n=$((n+1)); done; mkdir "$d" && touch "$d/late"`)...)
	if out := h.out.String(); code != 0 || strings.Contains(out, exampleValues()["pass"].(string)) || strings.Count(out, "\n-rw------- ") != 3 ||
		!strings.Contains(out, "process.env.NPM_TOKEN") || left() != 0 {
		t.Errorf("exit %d, %q, %d folders left: %s", code, out, left(), &h.errOut)
	}
	if stays, err := os.ReadDir(filepath.Join(h.ConfigDir, "key-use")); err != nil || len(stays) != 1 || stays[0].Name() != "npm.cjs" {
		t.Errorf("%v stay, %v", stays, err)
	}
	if _, err := keyNodeFile(filepath.Join(t.TempDir(), "none"), npmEnv); !isUnavailable(err) {
		t.Errorf("a file that can't be written: %v", err)
	}
	for _, p := range keywire.Profiles() { // the file reads the pass from the first name
		if strings.Trim(p.PassEnv[0], "ABCDEFGHIJKLMNOPQRSTUVWXYZ_") != "" {
			t.Errorf("%s: a shell may drop %q", p.Name, p.PassEnv[0])
		}
	}
}

// A person may name the CLI's folder from the current one. The program gets
// whole paths: Node takes any other for the name of a package and doesn't
// start, and a program may change its folder.
func TestTheProgramGetsWholePaths(t *testing.T) {
	certFolder(t)
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("waiting", "no"))
	t.Chdir(filepath.Dir(h.ConfigDir))
	h.ConfigDir = filepath.Base(h.ConfigDir)
	code := h.key(t, useSh(`echo "$SSL_CERT_FILE"; echo "${NODE_OPTIONS#--require=}"`)...)
	for path := range strings.Lines(h.out.String()) {
		if !filepath.IsAbs(path) {
			t.Errorf("the program got the path %q", path)
		}
	}
	if code != 0 || strings.Count(h.out.String(), "\n") != 2 {
		t.Errorf("exit %d, %q: %s", code, &h.out, &h.errOut)
	}
}

// Once the program is over nobody finds the port any more, also before the
// request is ended.
func TestThePortIsClosedWithTheProgram(t *testing.T) {
	certFolder(t)
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("", ""))
	profile, cmd, err := h.keyProgram([]string{"npm"}, []string{"sh", "-c", `echo "$HTTPS_PROXY"`})
	if err != nil {
		t.Fatal(err)
	}
	v := exampleValues()
	g := &keyGrant{id: v["id"].(string), pass: v["pass"].(string), issuer: v["issuer"].(string)}
	if code, err := h.runWithKey(t.Context(), g, profile, cmd, nil); code != 0 || err != nil {
		t.Fatalf("exit %d, %v", code, err)
	}
	addr, ok := strings.CutPrefix(strings.TrimSpace(h.out.String()), "http://")
	if !ok {
		t.Fatalf("the program's proxy was %q", addr)
	}
	if c, err := net.Dial("tcp", addr); err == nil {
		c.Close()
		t.Errorf("the port %q is still open", addr)
	}
}

// keepAlive hears sig from now on, also after the test: the command sends it to
// this process once more, and that may come late. It must not end the tests.
func keepAlive(sig os.Signal) { signal.Notify(make(chan os.Signal, 1), sig) }

func TestASignalWhileWaitingEndsTheRequest(t *testing.T) {
	keepAlive(syscall.SIGTERM)
	helper, over := aHelper(), make(chan error, 1)
	helperAt(t, func(c net.Conn) {
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(10 * time.Second)) // a mistake must not hang the test
		in := bufio.NewReader(c)
		for {
			line, err := in.ReadBytes('\n')
			var m keywire.Control
			if err != nil || json.Unmarshal(line, &m) != nil {
				over <- err
				return
			}
			if m.Op == "wait" { // it answers nothing, and hears when the CLI goes
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				continue
			}
			out, _ := json.Marshal(helper.Do(t.Context(), m)) //nolint:gosec // G117: made up
			_, _ = c.Write(append(out, '\n'))
		}
	})
	h := newKeyHome(t, stateServer("waiting", "no"))
	args, ran := program(t)
	if code := h.key(t, args...); code != keySignalled+int(syscall.SIGTERM) || h.errOut.String() != keyWaits+"no key: stopped\n" || ran() {
		t.Errorf("exit %d, %q, ran %t", code, &h.errOut, ran())
	}
	if err := <-over; !errors.Is(err, io.EOF) {
		t.Errorf("the connection that asked is still open: %v", err)
	}
}

// A signal reaches the program, and the last count is still read and said.
func TestASignalWhileTheProgramRuns(t *testing.T) {
	keepAlive(syscall.SIGTERM)
	left := certFolder(t)
	helper := aHelper()
	helper.say["end"] = keywire.Reply{OK: true, Why: "exit", Uses: 2, Last: 200}
	handlerAt(t, helper)
	h := newKeyHome(t, stateServer("waiting", "no"))
	running, tells := io.Pipe()
	h.Stdout = tells
	go func() {
		_, _ = bufio.NewReader(running).ReadString('\n')
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()
	code := h.key(t, useSh("echo ready; exec sleep 30")...)
	if code != keySignalled+int(syscall.SIGTERM) || h.errOut.String() != keyWaits+"key used 2 times, last reply 200\n" || left() != 0 {
		t.Errorf("exit %d, %q, %d folders left", code, &h.errOut, left())
	}
}

func TestIgnoredSignalsStayIgnoredWithAKey(t *testing.T) {
	signal.Ignore(syscall.SIGHUP)
	defer signal.Reset(syscall.SIGHUP)
	certFolder(t)
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("waiting", "no"))
	if code := h.key(t, useSh("kill -HUP $PPID; sleep 0.3")...); code != 0 || !signal.Ignored(syscall.SIGHUP) {
		t.Errorf("exit %d, %q, ignored %t", code, &h.errOut, signal.Ignored(syscall.SIGHUP))
	}
}

// The certificate folder sends a signal once more, and the program must not
// take that for a second one. A program that doesn't end is ended.
func TestTheProgramHearsASignalOnce(t *testing.T) {
	for script, want := range map[string]struct {
		code int
		out  string
	}{
		`trap "echo heard" TERM; echo ready; n=0; while [ $n -lt 10 ]; do sleep 0.1; n=$((n+1)); done`: {0, "ready\nheard\n"},
		`trap "" TERM; echo ready; while :; do sleep 0.1; done`:                                        {keySignalled + int(syscall.SIGKILL), "ready\n"},
	} {
		t.Run(fmt.Sprint(want.code), func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command("sh", "-c", script)
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			in, said := bufio.NewReader(out), make(chan string, 1)
			first, _ := in.ReadString('\n')
			signals := make(chan os.Signal, 2)
			signals <- syscall.SIGTERM
			go func() {
				time.Sleep(300 * time.Millisecond) // two at one moment are one to a program
				signals <- syscall.SIGTERM
				rest, _ := io.ReadAll(in)
				said <- first + string(rest)
			}()
			began := time.Now()
			code := waitFor(cmd, signals)
			_ = cmd.Process.Kill() // a mistake must not hang the test
			if s := <-said; code != want.code || s != want.out || time.Since(began) > keyStopTime+3*time.Second {
				t.Errorf("exit %d after %s, said %q", code, time.Since(began), s)
			}
		})
	}
}
