//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Only the detached copy re-execs with CLI arguments instead of test flags.
// It has one server in its isolated fixture config.
func init() {
	helperVariables = append(helperVariables, "CADENZA_TEST_KEY_CHILD", "CADENZA_TEST_KEY_CA", "CADENZA_TEST_KEY_HARDEN", "CADENZA_TEST_KEY_SWAP", "CADENZA_TEST_KEY_SHUT", "GORACE")
	if len(os.Args) == 3 && os.Args[2] == launch.EnterArg {
		os.Exit(NewApp("test").Run([]string{"key", launch.EnterArg}))
	}
	shutIn()
	if os.Getenv("CADENZA_TEST_KEY_CHILD") == "yes" && len(os.Args) == 5 && os.Args[4] == "--keeper" {
		os.Exit(keyProcess().Run([]string{"key", "--server", "", "--keeper"}))
	}
}

func TestKeyCallerProcess(t *testing.T) {
	if os.Getenv("CADENZA_TEST_KEY_CHILD") != "yes" {
		return
	}
	if slices.Contains(flag.Args(), "IGNORED") {
		signal.Ignore(syscall.SIGHUP, syscall.SIGINT)
	}
	os.Exit(keyProcess().Run(flag.Args()))
}

// keyProcess is a copy of the command that ends at its first call to the server
// if others could still read its memory. Every call follows one more secret.
func keyProcess() *App {
	a := NewApp("test")
	if ca := os.Getenv("CADENZA_TEST_KEY_CA"); ca != "" && !trustOnly(a.HTTP, ca) {
		os.Exit(95)
	}
	a.HTTP.Transport = shutFirst{a.HTTP.Transport}
	if os.Getenv("CADENZA_TEST_KEY_HARDEN") == "fails" {
		harden = func() error { return errors.New("not possible here") }
	}
	swap := os.Getenv("CADENZA_TEST_KEY_SWAP")
	swapIsSafe = func() bool { return !strings.HasPrefix(swap, "readable") }
	if swap != "" && swap != "readable, locked" {
		if syscall.Setrlimit(unix.RLIMIT_MEMLOCK, &syscall.Rlimit{}) != nil {
			os.Exit(96)
		}
	}
	return a
}

// trustOnly has a client trust the certificate in a file and no other. Go passes
// over SSL_CERT_FILE on a Mac and asks the system's keychain.
func trustOnly(c *http.Client, file string) bool {
	tr, ok := c.Transport.(*http.Transport)
	b, err := os.ReadFile(file) //nolint:gosec // the certificate of the test's own server
	roots := x509.NewCertPool()
	if !ok || err != nil || !roots.AppendCertsFromPEM(b) {
		return false
	}
	tr.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	return true
}

// emptyProgram does nothing and ends with 0. A Mac has it in another folder.
var emptyProgram = func() string {
	if _, err := os.Stat("/bin/true"); err != nil {
		return "/usr/bin/true"
	}
	return "/bin/true"
}()

type shutFirst struct{ next http.RoundTripper }

func (s shutFirst) RoundTrip(r *http.Request) (*http.Response, error) {
	if readableByOthers() {
		os.Exit(97)
	}
	return s.next.RoundTrip(r)
}

// Where memory can't be locked the agent hears it before anybody is asked, and
// it goes on only with a swap that is no risk, or by its human's word.
func TestKeyWithoutLockedMemory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may lock as much as it likes")
	}
	f, run, _ := newKeyRunner(t)
	ask := func(swap string, code int, more ...string) string {
		f.Lock()
		f.swap = swap
		f.plan = w.Request{}
		f.Unlock()
		return run(code, slices.Concat([]string{"use", "TOKEN", "--why", "read"}, more, []string{"--", "/bin/sh", "-c", "exit 19"})...)
	}
	for _, c := range []struct {
		name, swap string
		more       []string
		signed     bool
		says       string // first
	}{
		{"a safe swap", "safe", nil, false, unlockedSafe},
		{"accepted", "readable", []string{"--unlocked"}, true, unlockedSwap},
		{"locked memory beside a readable swap", "readable, locked", nil, true, "http"},
		{"nothing to say", "", nil, false, "http"},
	} {
		got := ask(c.swap, 19, c.more...)
		f.Lock()
		unlocked := c.swap == "safe" || c.swap == "readable"
		if f.plan.ID == "" || f.plan.Swap != c.signed || f.plan.Unlocked != unlocked || !strings.HasPrefix(got, c.says) {
			t.Errorf("%s: %q, signed %t and %t", c.name, got, f.plan.Swap, f.plan.Unlocked)
		}
		f.Unlock()
	}
	got := ask("readable", 3)
	f.Lock()
	defer f.Unlock()
	if f.plan.ID != "" || !strings.Contains(got, "no key: unlocked") || !strings.Contains(got, "--unlocked") {
		t.Errorf("a readable swap: %q", got)
	}
}

// The helper refuses where its memory stays open, before it reads anything
// secret: the caller hears that it is lost, and nobody is asked.
func TestKeyHelperEndsWhereItsMemoryStaysOpen(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.env = []string{"CADENZA_TEST_KEY_HARDEN=fails"}
	got := run(3, "use", "TOKEN", "--why", "read", "--", emptyProgram)
	f.Lock()
	defer f.Unlock()
	if f.plan.ID != "" || !strings.Contains(got, "no key: lost") {
		t.Errorf("asked %q, %q", f.plan.ID, got)
	}
}

const invented = "fictitious+λ/?_test-value"

func checkKeyMarker(t *testing.T, b []byte) {
	t.Helper()
	for _, s := range []string{invented, hex.EncodeToString([]byte(invented)), url.QueryEscape(invented), url.PathEscape(invented), base64.RawStdEncoding.EncodeToString([]byte(invented)), w.Base64([]byte(invented))} {
		if bytes.Contains(b, []byte(s)) {
			t.Error("marker left the program")
		}
	}
}

type keyFixture struct {
	sync.Mutex
	t        *testing.T
	pub      ed25519.PublicKey
	plan     w.Request
	sealed   string
	starts   []w.Statement
	receipts []w.Statement
	reports  []string
	stop     bool
	mode     string
	duration w.Duration
	logout   chan struct{}
	ends     []string
	open     []w.Grant // of other names of the session, until their end is said
	ended    []string  // which of them it was said of
	swap     string    // memory can't be locked; whether its swap is safe
	env      []string
	instead  func(op string, out http.ResponseWriter) bool // answers a signed call itself, or doesn't
	called   func()                                        // when anything is called, before it is answered
	asked    func()                                        // when a request arrives, before anybody answers
	wrap     []string                                      // what the next commands run in
	heard    bytes.Buffer                                  // everything that was sent here
	reached  bool                                          // something was
	server   string
}

func (f *keyFixture) ServeHTTP(out http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	t := f.t
	f.reached = true
	if f.called != nil {
		f.called()
	}
	b, _ := io.ReadAll(r.Body)
	fmt.Fprintln(&f.heard, r.URL, r.Header, string(b))
	checkKeyMarker(t, b)
	checkKeyMarker(t, []byte(r.URL.String()))
	for _, v := range r.Header {
		checkKeyMarker(t, []byte(strings.Join(v, " ")))
	}
	var p w.Post
	_ = json.Unmarshal(b, &p)
	send := func(v any) { send(out, v) }
	token := r.Header.Get("Authorization")
	machine := func() {
		if token != "Bearer machine-key" {
			t.Error("expected machine authentication")
		}
	}
	session := func() {
		if token != "Bearer session-key" {
			t.Error("expected session authentication")
		}
	}
	switch r.URL.Path {
	case "/api/v1/version":
		send(spec.Version{Features: []string{spec.FeatureAgentKeys}})
	case "/api/v1/key-context":
		machine()
		send(w.Context{Server: "https://" + r.Host, Machine: "computer", Account: "account"})
	case "/api/v1/key-helpers":
		machine()
		body := []byte(p.Statement)
		pair, e := w.ParsePair(body)
		if e != nil {
			t.Error("pair")
		}
		f.pub = pair.Public
		f.verify(p, body, w.PrefixPair)
		if f.mode == "removed" {
			out.WriteHeader(http.StatusConflict)
			send(refusals["not_paired"])
			return
		}
		send(spec.KeyState{State: w.New})
	case "/api/v1/key-status":
		machine()
		send(w.Status{State: w.Allowed, HelperID: w.HelperID(f.pub)})
	case "/api/v1/key-grants":
		session()
		send(f.grants())
	case "/api/v1/key-requests":
		session()
		f.ask(out, p)
	default:
		if !f.refusesStart(out, r.URL.Path) {
			send(f.operation(r.URL.Path, p, token))
		}
	}
}

// refusesStart answers a start as the mode says, and any call as the test does.
func (f *keyFixture) refusesStart(out http.ResponseWriter, path string) bool {
	reason, conflict := strings.CutPrefix(f.mode, "conflict ")
	switch {
	case f.instead != nil && f.instead(path[strings.LastIndexByte(path, '/')+1:], out):
	case !strings.HasSuffix(path, "/"+w.OpStart):
		return false
	case f.mode == "start limit":
		out.Header().Set("Retry-After", "90")
		out.WriteHeader(http.StatusTooManyRequests)
	case conflict:
		out.WriteHeader(http.StatusConflict)
		send(out, &spec.Error{Error: spec.ErrorBody{Kind: "conflict", Reason: reason}})
	default:
		return false
	}
	return true
}

func send(out http.ResponseWriter, v any) { _ = json.NewEncoder(out).Encode(v) }

// ask answers a request, already with what a person sealed for it.
func (f *keyFixture) ask(out http.ResponseWriter, p w.Post) {
	t := f.t
	body := []byte(p.Request)
	f.verify(p, body, w.PrefixRequest)
	plan, e := w.ParseRequest(body)
	if e != nil || !kernel.HasPrefix(plan.ID, "kr") {
		t.Errorf("the server refuses this request: id %q, %v", plan.ID, e)
	}
	if why := refusals[f.mode]; why != nil {
		out.WriteHeader(http.StatusConflict)
		send(out, why)
		return
	}
	if f.mode == "unread" {
		out.WriteHeader(http.StatusBadRequest)
		send(out, &spec.Error{Error: spec.ErrorBody{Kind: "invalid", Message: "the message is broken"}})
		return
	}
	f.plan = plan
	if f.asked != nil {
		f.asked()
	}
	if plan.IsPasskey() {
		send(out, spec.KeyState{State: w.Waiting})
		return
	}
	sealed, e := w.Seal(body, slices.Repeat([][]byte{[]byte(invented)}, max(1, len(plan.Fields))), f.duration, time.Now().Unix())
	if e != nil {
		t.Error("seal")
	}
	f.sealed = w.Base64(sealed)
	send(out, spec.KeyState{State: w.Waiting})
}

func (f *keyFixture) operation(path string, p w.Post, token string) w.State {
	t := f.t
	if token != "" {
		t.Error("unexpected bearer")
	}
	body := []byte(p.Statement)
	f.verify(p, body, w.PrefixStatement)
	s, e := w.ParseStatement(body)
	if s.Op == w.OpEnd && f.endsAnother(s) {
		return w.State{ID: s.ID, State: w.Closed, Result: w.Lost}
	}
	if e != nil || s.ID != f.plan.ID || path != "/api/v1/key-requests/"+s.ID+"/"+s.Op {
		t.Error("statement or path")
	}
	reply := w.State{ID: s.ID, State: w.Live, Attempt: s.Attempt}
	switch s.Op {
	case w.OpCheck:
		if f.mode == "stop-running" && slices.Contains(f.reports, w.Running) {
			return w.State{ID: s.ID, State: w.Closed, Result: w.Stopped}
		}
		reply.Sealed = f.sealed
		f.sealed = ""
		reply.Duration = f.duration
		reply.Remaining = 900
		if f.mode == "time-over" {
			reply.Remaining = 2
		}
		reply.Until = time.Now().Unix() + 900
	case w.OpStart:
		f.starts = append(f.starts, s)
		reply.Authorized = !f.stop
		if f.stop {
			reply.State = w.Closed
			reply.Result = w.Stopped
		}
	case w.OpReport:
		f.reports = append(f.reports, s.Result)
		f.receipts = append(f.receipts, s)
	case w.OpEnd:
		f.end(s.Reason)
	default:
		t.Error("unexpected operation")
	}
	return f.alter(s.Op, reply)
}

func (f *keyFixture) end(reason string) {
	f.ends = append(f.ends, reason)
	if reason == w.EndLogout && f.logout != nil {
		close(f.logout)
		f.logout = nil
	}
}

// endsAnother says whether s ends a key that an earlier helper left open, or one
// that another command ended first: it stays as it ended.
func (f *keyFixture) endsAnother(s w.Statement) bool {
	i := slices.IndexFunc(f.open, func(g w.Grant) bool { return g.ID == s.ID })
	if i >= 0 && s.Reason == w.EndLost {
		f.ended, f.open = append(f.ended, s.ID), slices.Delete(f.open, i, i+1)
		return true
	}
	return slices.Contains(f.ended, s.ID)
}

func (f *keyFixture) verify(p w.Post, body []byte, prefix string) {
	checkKeyMarker(f.t, body)
	sig, e := w.FromBase64(p.Sig)
	if e != nil || w.Verify(f.pub, prefix, w.Signed{Body: body, Sig: sig}) != nil {
		f.t.Error("bad signature")
	}
}

type keyRunner func(int, ...string) string

func newKeyRunner(t *testing.T) (*keyFixture, keyRunner, string) {
	return keyRunnerWithInput(t, nil)
}

// asAnAgent undoes what an earlier test's `cadenza key` did to this test
// program, which stands for the agent: with its memory shut, a helper can't
// see which program it is.
var asAnAgent = func() {}

func keyRunnerWithInput(t *testing.T, input *os.File) (*keyFixture, keyRunner, string) {
	asAnAgent()
	f := &keyFixture{t: t}
	srv := ownKeyServer(t, f)
	f.server = srv.URL
	// The path of a key's socket is 49 bytes longer than this folder's, and may
	// have 103. The temporary folder of a Mac leaves too little of that.
	base := os.TempDir()
	if len(base) > 40 {
		base = "/tmp"
	}
	dir, e := os.MkdirTemp(base, "kc")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	a := NewApp("test")
	a.ConfigDir = dir
	must(t, a.saveConfig(&Config{Server: srv.URL, MachineID: "computer"}, "machine-key"))
	must(t, a.saveSessionKey(srv.URL, "agent", "thread", "session-key"))
	cert := filepath.Join(dir, "certificate")
	must(t, os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0600))
	run := func(code int, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		line := slices.Concat(f.wrap, []string{os.Args[0], "-test.run=^TestKeyCallerProcess$", "--", "key"}, args)
		cmd := exec.CommandContext(ctx, line[0], line[1:]...) //nolint:gosec // re-exec the test binary with fixed fixture arguments
		if input != nil {
			cmd.Stdin = input
		}
		cmd.Env = []string{"CADENZA_CONFIG_DIR=" + dir, "CADENZA_TEST_KEY_CHILD=yes", "CADENZA_AGENT_KEYS=on", "CADENZA_SESSION=thread", "CADENZA_AGENT=agent", "CADENZA_TEST_KEY_CA=" + cert, "GORACE=atexit_sleep_ms=0"}
		cmd.Env = append(cmd.Env, f.env...)
		if f.swap != "" {
			cmd.Env = append(cmd.Env, "CADENZA_TEST_KEY_SWAP="+f.swap)
		}
		b, _ := cmd.CombinedOutput()
		checkKeyMarker(t, b)
		f.Lock()
		reached := f.reached
		f.Unlock()
		if !reached {
			t.Fatalf("%s: the command never reached the test's server: exit %d, %q", args[0], cmd.ProcessState.ExitCode(), b)
		}
		if cmd.ProcessState.ExitCode() != code {
			t.Fatalf("%s: exit %d, want %d: %q", args[0], cmd.ProcessState.ExitCode(), code, b)
		}
		return string(b)
	}
	words := strings.Fields(run(0, "pair"))
	if len(words) != 9 || !slices.Equal(words[1:], strings.Fields(run(0, "status"))[1:]) {
		t.Fatal("local words")
	}
	return f, run, dir
}

// The command and its helper both get to the test's server, wherever the system
// keeps the certificates it trusts. If this fails, no test here says anything
// about keys.
func TestKeyCommandAndHelperReachTheTestServer(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.env = []string{"SSL_CERT_FILE=/no/such/file", "SSL_CERT_DIR=/no/such/folder"}
	run(0, "use", "TOKEN", "--why", "read", "--", emptyProgram)
	f.Lock()
	defer f.Unlock()
	if len(f.starts) != 1 || !slices.Equal(f.reports, []string{w.Running, w.Worked}) {
		t.Errorf("%d starts, reports %q", len(f.starts), f.reports)
	}
}

// Whoever has a server with a certificate of their own names it once, and the
// helper trusts it too.
func TestKeyHelperTrustsTheCertificatesOfItsCaller(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a Mac trusts what is in its keychain")
	}
	f, run, dir := newKeyRunner(t)
	f.env = []string{"CADENZA_TEST_KEY_CA=", "SSL_CERT_FILE=" + filepath.Join(dir, "certificate")}
	run(0, "use", "TOKEN", "--why", "read", "--", emptyProgram)
}

func TestKeyProcess(t *testing.T) {
	f, run, dir := newKeyRunner(t)
	script := `test -n "$TOKEN" || exit 98; printf '%s' "$TOKEN"; printf '%s' "$TOKEN" >&2;exit 18`
	if text := run(18, "use", "TOKEN", "--why", "read", "--", "/bin/sh", "-c", script); !strings.Contains(text, "/settings/agent-keys/kr_") || !strings.Contains(text, "once") || !strings.Contains(text, "........") {
		t.Fatal("request link, Once or masking")
	}
	f.Lock()
	f.duration = w.QuarterHour
	f.Unlock()
	run(18, "ask", "OTHER", "--field", "token:TOKEN", "--for", "15m", "--why", "read", "--", "/bin/sh", "-c", script)
	run(18, "run", "OTHER", "--", "/bin/sh", "-c", script)
	run(3, "run", "OTHER", "--", "/bin/sh", "-c", invented)
	f.Lock()
	f.stop = true
	f.Unlock()
	run(3, "run", "OTHER", "--", "/bin/sh", "-c", script)
	f.Lock()
	defer f.Unlock()
	if len(f.starts) != 4 || f.starts[0].Kind != w.Automatic || f.starts[2].Kind != w.Run || !slices.Equal(f.reports, []string{w.Running, w.Failed, w.Running, w.Failed, w.Running, w.Failed}) {
		t.Error("start or report sequence")
	}
	must(t, filepath.Walk(dir, func(path string, info os.FileInfo, e error) error {
		if e == nil && info.Mode().IsRegular() {
			data, e := os.ReadFile(path) //nolint:gosec // private disposable fixture directory
			if e != nil {
				return e
			}
			checkKeyMarker(t, data)
		}
		return e
	}))
}

func (f *keyFixture) grants() w.Grants {
	if len(f.open) > 0 {
		return w.Grants{Grants: slices.Clone(f.open)}
	}
	if f.mode == "missing" {
		return w.Grants{Grants: []w.Grant{{ID: f.plan.ID, Name: "OLD", State: w.Live}}}
	}
	if f.mode == "given, ended" {
		return w.Grants{Grants: []w.Grant{{ID: kernel.NewID("kr"), Name: "JOB", State: w.Closed, Result: w.Ended, Until: time.Now().Unix() + 900}}}
	}
	if result, ok := strings.CutPrefix(f.mode, "ended "); ok && result != "" {
		return w.Grants{Grants: []w.Grant{{ID: kernel.NewID("kr"), Name: "JOB", State: w.Closed, Result: result}}}
	}
	if slices.Contains(f.ends, w.EndLost) {
		return w.Grants{Grants: []w.Grant{{ID: f.plan.ID, Name: f.plan.Name, State: w.Closed, Result: w.Lost, Until: time.Now().Unix() + 900}}}
	}
	return w.Grants{}
}

func (f *keyFixture) alter(op string, r w.State) w.State {
	if op == w.OpStart {
		switch f.mode {
		case "attempt":
			r.Attempt++
		case "id":
			r.ID = "different"
		case "no":
			r.Authorized = false
		}
	}
	if op == w.OpReport && f.mode == "report lost" {
		r.ID = "different"
	}
	if op == w.OpCheck {
		switch f.mode {
		case "empty":
			r.Sealed = ""
		case "duration":
			r.Duration = w.Hour
		case "expired":
			r.Remaining = 0
		case "refused":
			r.State = w.Closed
			r.Result = w.Refused
		case "done":
			r = w.State{ID: r.ID, State: w.Closed, Result: w.Done}
		}
	}
	return r
}

// refusals are a server's answers to an ask, by the fixture's mode.
var refusals = map[string]*spec.Error{
	"not_paired":   {Error: spec.ErrorBody{Kind: "conflict", Reason: kernel.ReasonNotPaired}},
	"blocked":      {Error: spec.ErrorBody{Kind: "conflict", Reason: kernel.ReasonBlocked}},
	"stale":        {Error: spec.ErrorBody{Kind: "conflict", Reason: kernel.ReasonStale}},
	"needs_update": {Error: spec.ErrorBody{Kind: "conflict", Reason: kernel.ReasonNeedsUpdate}},
	"too_many":     {Error: spec.ErrorBody{Kind: "rate_limited", Reason: kernel.ReasonTooMany, RetryAfter: 90}},
}

// The agent hears why the server took no request, and nothing is ended that
// never began.
func TestKeyNotAsked(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	for mode := range refusals {
		f.Lock()
		f.mode = mode
		f.Unlock()
		text := run(3, "use", "TOKEN", "--why", "read", "--", "/bin/sh", "-c", "exit 55")
		if !strings.Contains(text, "no key: "+mode) || mode == "too_many" && !strings.Contains(text, "1m30s") {
			t.Errorf("%s: %q", mode, text)
		}
	}
	f.Lock()
	defer f.Unlock()
	if len(f.ends) != 0 {
		t.Errorf("ends %q", f.ends)
	}
}

// A computer its human removed can't pair with the identity it has: it hears
// what gives it a new one, not that the server is away.
func TestKeyPairAfterRemovalSaysToSignInAgain(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.Lock()
	f.mode = "removed"
	f.Unlock()
	if text := run(3, "pair"); !strings.Contains(text, "removed this computer") || !strings.Contains(text, "cadenza login") || strings.Contains(text, "offline") {
		t.Errorf("pair after removal: %q", text)
	}
}

func TestKeyFailures(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	for _, mode := range []string{"attempt", "id", "no", "empty", "duration", "expired", "refused"} {
		f.Lock()
		f.mode = mode
		f.Unlock()
		args := []string{"use", "JOB_" + mode, "--why", "read"}
		if mode == "expired" {
			args = append(args, "--field", "otp:CODE")
		}
		args = append(args, "--", "/bin/sh", "-c", "exit 55")
		run(3, args...)
	}
	f.Lock()
	f.mode = "missing"
	f.Unlock()
	if !strings.Contains(run(3, "run", "OLD", "--", "/bin/sh"), "lost") {
		t.Error("missing owner")
	}
	f.Lock()
	defer f.Unlock()
	if !slices.Equal(f.ends, []string{w.EndLost, w.EndLost, w.EndDeadline, w.EndLost}) || !slices.Equal(f.reports, []string{w.DidNotRun, w.DidNotRun, w.DidNotRun}) {
		t.Errorf("ends %q, reports %q", f.ends, f.reports)
	}
}

// Only a key that was given can have been stopped.
func TestKeyRunSaysHowTheLastRequestEnded(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	for result, want := range map[string]string{"": "refused", w.Refused: "refused", w.Ended: "refused", w.Expired: "expired", w.Over: "expired", w.Stopped: "stopped", w.Lost: "lost"} {
		f.Lock()
		f.mode = "ended " + result
		f.Unlock()
		if got := run(3, "run", "JOB", "--", "/bin/sh"); !strings.Contains(got, "no key: "+want) {
			t.Errorf("after %q: %s, want %s", result, got, want)
		}
	}
}

func TestKeyRunAfterAGivenKeyWasUsedSaysSo(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.Lock()
	f.mode = "given, ended"
	f.Unlock()
	if got := run(3, "run", "JOB", "--", "/bin/sh"); !strings.Contains(got, "no key: used, or ended. Ask again.") {
		t.Errorf("the person gave it, and the agent hears %s", got)
	}
}

func TestKeyStoppedBeforeFirstUse(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.Lock()
	f.stop = true
	f.duration = w.QuarterHour
	f.Unlock()
	run(3, "ask", "STOPPED", "--for", "15m", "--why", "read", "--", "/bin/sh")
	run(3, "run", "STOPPED", "--", "/bin/sh")
	f.Lock()
	defer f.Unlock()
	if len(f.starts) != 1 {
		t.Error("keeper still accepts starts after Stop")
	}
}

func TestKeyLogoutSendsEnd(t *testing.T) {
	f, run, dir := newKeyRunner(t)
	ended := make(chan struct{})
	f.Lock()
	f.duration = w.QuarterHour
	f.logout = ended
	f.Unlock()
	run(0, "ask", "JOB", "--for", "15m", "--why", "read", "--", "/bin/sh", "-c", "exit 0")
	a, _, _, _ := newHelpApp(t)
	a.ConfigDir = dir
	must(t, cmdLogout(t.Context(), a, nil))
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Error("no signed end after logout")
	}
}

func TestKeyIgnoredWhileWaiting(t *testing.T) {
	_, run, _ := newKeyRunner(t)
	run(19, "use", "IGNORED", "--why", "read", "--", "/bin/sh", "-c", "kill -HUP $$; kill -INT $$; exit 19")
}

// The test process and the detached helper have the same user. A run on the
// listening socket needs the caller's streams, not a transfer of field values.
func TestKeyRunSocketWaitsForStreams(t *testing.T) {
	f, run, dir := newKeyRunner(t)
	f.Lock()
	f.duration = w.QuarterHour
	f.Unlock()
	run(0, "ask", "JOB", "--for", "15m", "--why", "read", "--", emptyProgram)
	defer func() { f.Lock(); f.stop = true; f.Unlock(); run(3, "run", "JOB", "--", emptyProgram) }()
	paths, err := filepath.Glob(filepath.Join(dir, "agents", "*", keyHash("agent", "thread", "JOB")))
	must(t, err)
	if len(paths) != 1 {
		t.Fatal("missing helper")
	}
	c, err := keyDial(paths[0])
	must(t, err)
	defer c.Close()
	must(t, c.SetDeadline(time.Now().Add(5*time.Second)))
	var invitation keyReply
	if !keyWrite(c, w.Request{Name: "JOB", Folder: "/", Argv: []string{"true"}, Program: emptyProgram}) || !keyRead(c, &invitation) || !invitation.Execute {
		t.Fatal("no request for streams")
	}
	must(t, c.CloseWrite())
	data, err := io.ReadAll(c)
	must(t, err)
	if len(data) != 0 {
		t.Fatal("unexpected payload")
	}
}

// A program that stays behind would hold the lock of its name for as long as
// it runs, and nothing could be asked under that name.
func TestKeyProgramGetsNoFileOfTheHelper(t *testing.T) {
	_, run, _ := newKeyRunner(t)
	open := `for fd in 3 4 5 6 7 8 9; do if (true >&"$fd") 2>/dev/null; then exit $((40 + fd)); fi; done`
	run(0, "use", "TOKEN", "--why", "read", "--", "/bin/sh", "-c", open)
}

func TestKeyStopEndsTheRunningProgram(t *testing.T) {
	in, writer, err := os.Pipe()
	must(t, err)
	defer writer.Close()
	defer in.Close()
	f, run, _ := keyRunnerWithInput(t, in)
	f.Lock()
	f.mode = "stop-running"
	f.Unlock()
	for i, ask := range [][]string{{"use", "ONCE"}, {"ask", "JOB", "--for", "15m"}} {
		if ask[0] == "ask" {
			f.Lock()
			f.duration, f.reports = w.QuarterHour, nil
			f.Unlock()
		}
		run(137, append(ask, "--why", "read", "--input", "--", "/bin/sh", "-c", "read line")...)
		f.Lock()
		if last := f.receipts[2*i+1]; !slices.Equal(f.reports, []string{w.Running, w.Failed}) || last.Status != 137 || last.Reason != w.Stopped {
			t.Errorf("%s: reports after Stop: %v, %+v", ask[0], f.reports, last)
		}
		f.Unlock()
	}
	// What the agent reads must not promise that its command goes on.
	if !strings.Contains(keyHelp, "Running commands end too.") {
		t.Error("the help doesn't say that Stop ends a running command")
	}
}

// The end of the time ends a command that still runs, as Stop does.
func TestKeyTimeOverEndsTheRunningProgram(t *testing.T) {
	in, writer, err := os.Pipe()
	must(t, err)
	defer writer.Close()
	defer in.Close()
	f, run, _ := keyRunnerWithInput(t, in)
	f.Lock()
	f.duration = w.QuarterHour
	f.mode = "time-over"
	f.Unlock()
	run(137, "ask", "JOB", "--for", "15m", "--why", "read", "--input", "--", "/bin/sh", "-c", "read line")
	f.Lock()
	defer f.Unlock()
	if !slices.Equal(f.reports, []string{w.Running, w.Failed}) || f.receipts[1].Status != 137 || f.receipts[1].Reason != w.Expired {
		t.Errorf("reports after the time was over: %v", f.receipts)
	}
}

// A sign-out ends a command that was given its key once, too.
func TestKeyLogoutEndsTheRunningProgram(t *testing.T) {
	in, writer, err := os.Pipe()
	must(t, err)
	defer writer.Close()
	defer in.Close()
	f, run, dir := keyRunnerWithInput(t, in)
	out := make(chan error, 1)
	go func() {
		for f.runningReports(1) == 0 {
			time.Sleep(10 * time.Millisecond)
		}
		a, _, _, _ := newHelpApp(t)
		a.ConfigDir = dir
		out <- cmdLogout(t.Context(), a, nil)
	}()
	run(137, "use", "ONCE", "--why", "read", "--input", "--", "/bin/sh", "-c", "read line")
	must(t, <-out)
	f.Lock()
	defer f.Unlock()
	if last := f.receipts[len(f.receipts)-1]; last.Result != w.Failed || last.Reason != w.Stopped {
		t.Errorf("after the sign-out: %+v", last)
	}
}

// A script that was changed while the person decided doesn't run, and neither
// the key nor the request stays.
func TestKeyChangedScriptDoesNotRun(t *testing.T) {
	f, run, dir := newKeyRunner(t)
	script := filepath.Join(dir, "script")
	for i, ask := range [][]string{{"use", "ONCE"}, {"ask", "JOB", "--for", "15m"}} {
		must(t, os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o600))
		f.Lock()
		f.duration = w.Duration(i) * w.QuarterHour
		f.asked = func() { _ = os.WriteFile(script, []byte("#!/bin/sh\ncat $0\n"), 0o600) }
		f.Unlock()
		asked := time.Now()
		got := run(3, append(ask, "--why", "read", "--", "/bin/sh", script)...)
		// The agent hears it first, the server right after.
		for f.Lock(); len(f.ends) <= i && time.Since(asked) < 15*time.Second; f.Lock() {
			f.Unlock()
			time.Sleep(10 * time.Millisecond)
		}
		if !strings.Contains(got, "no key: changed.") || len(f.starts) != 0 || len(f.ends) != i+1 || f.ends[i] != w.EndCancel {
			t.Errorf("%s: %q, %d starts, ends %q", ask[0], got, len(f.starts), f.ends)
		}
		f.Unlock()
	}
}

// What a program left behind that ended both its watcher and its helper goes
// with the next question under that name.
func TestKeyNextQuestionEndsWhatWasLeft(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("written for Linux")
	}
	f, run, dir := newKeyRunner(t)
	f.Lock()
	f.duration = w.QuarterHour
	f.Unlock()
	left := filepath.Join(dir, "left")
	script := `setsid sh -c 'echo $$ >"$1"; exec sleep 600' sh "$1" >/dev/null 2>&1 & while ! test -s "$1"; do :; done
helper=$(cut -d' ' -f4 "/proc/$PPID/stat"); kill -STOP "$PPID"; kill -KILL "$helper" "$PPID"; sleep 600`
	run(3, "ask", "JOB", "--for", "15m", "--why", "read", "--", "/bin/sh", "-c", script, "sh", left)
	b, err := os.ReadFile(left)
	must(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	must(t, err)
	defer func() { _ = syscall.Kill(pid, syscall.SIGKILL) }()
	if syscall.Kill(pid, 0) != nil {
		t.Fatal("nothing was left")
	}
	run(0, "ask", "JOB", "--for", "15m", "--why", "read", "--", emptyProgram)
	for range 300 {
		if stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err != nil || strings.Contains(string(stat), ") Z ") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("it still runs")
}
