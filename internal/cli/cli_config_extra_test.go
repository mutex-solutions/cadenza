package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

type cliHarness struct {
	t                         *testing.T
	dir, configDir, cwd, home string
	env                       map[string]string
	sleeps                    []time.Duration
	fileLimit                 int64
}

func newCLIHarness(t *testing.T) *cliHarness {
	t.Helper()
	dir := t.TempDir()
	cwd := filepath.Join(dir, "work")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	return &cliHarness{t: t, dir: dir, configDir: filepath.Join(dir, "config"), cwd: cwd, home: filepath.Join(dir, "home"),
		env: map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1", noGuideRefreshEnv: "1"}}
}

func (h *cliHarness) app(stdout, stderr io.Writer) *App {
	return &App{JSON: true, Stdin: strings.NewReader(""), Stdout: stdout, Stderr: stderr, Getenv: func(k string) string { return h.env[k] },
		HTTP: http.DefaultClient, ConfigDir: h.configDir, Cwd: h.cwd, Home: h.home, Version: "0.1.0", Hostname: "vm-03", fileLimit: h.fileLimit,
		Sleep: func(_ context.Context, d time.Duration) error {
			h.sleeps = append(h.sleeps, d)
			return nil
		}}
}

func (h *cliHarness) run(args ...string) (string, string, int) {
	h.t.Helper()
	var out, errOut bytes.Buffer
	code := h.app(&out, &errOut).Run(args)
	return out.String(), errOut.String(), code
}

type authRecorder struct {
	mu     sync.Mutex
	values map[string]string
}

func (r *authRecorder) record(key string, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.values == nil {
		r.values = map[string]string{}
	}
	r.values[key] = req.Header.Get("Authorization")
}

func (r *authRecorder) get(key string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.values[key]
}

// A session key that cannot be saved stays in memory for this run, warns,
// and the command still succeeds.
func TestSessionKeySaveFailureWarnsAndRuns(t *testing.T) {
	w := newWorld(t)
	w.login()
	sessions := filepath.Join(w.dir, "config", "sessions")
	if err := os.RemoveAll(sessions); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessions, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.env["CLAUDE_CODE_SESSION_ID"] = "sess-new"
	w.stderr.Reset()
	out, code := w.run("artifacts")
	if code != 0 {
		t.Fatalf("artifacts must succeed with the key in memory: exit %d %s", code, w.stderr.String())
	}
	if !strings.Contains(out, "threads") {
		t.Fatalf("artifacts output: %s", out)
	}
	if !strings.Contains(w.stderr.String(), "could not save the session key") {
		t.Fatalf("must warn that the key could not be saved: %q", w.stderr.String())
	}
}

type serverPairingFixture struct {
	h       *cliHarness
	f1, f2  *fakeAPI
	rec     *authRecorder
	capture *httptest.Server
	hits    *atomic.Int32
}

func newServerPairingFixture(t *testing.T) *serverPairingFixture {
	t.Helper()
	p := &serverPairingFixture{h: newCLIHarness(t), rec: &authRecorder{}, f1: newFakeAPI(t), f2: newFakeAPI(t), hits: &atomic.Int32{}}
	p.f1.handle("GET /api/v1/threads", func(w http.ResponseWriter, r *http.Request) {
		p.rec.record("f1-threads", r)
		_ = json.NewEncoder(w).Encode(spec.ThreadList{})
	})
	p.f1.handle("POST /api/v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		p.rec.record("f1-mint", r)
		_, _ = io.WriteString(w, `{"session_id":"s-1","session_key":"fresh-session-key"}`)
	})
	p.f2.handle("GET /api/v1/threads", func(w http.ResponseWriter, r *http.Request) {
		p.rec.record("f2-threads", r)
		_ = json.NewEncoder(w).Encode(spec.ThreadList{})
	})
	p.capture = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.hits.Add(1)
		http.Error(w, "capture", http.StatusTeapot)
	}))
	t.Cleanup(p.capture.Close)
	setup := p.h.app(io.Discard, io.Discard)
	must(t, setup.saveConfig(&Config{Server: p.f1.srv.URL, MachineName: "one"}, "machine-key-one"))
	must(t, setup.saveConfig(&Config{Server: p.f2.srv.URL, MachineName: "two"}, "machine-key-two"))
	must(t, setup.saveSessionKey(p.f1.srv.URL, "claude-code", "sess-1", "session-key-one"))
	must(t, setup.saveSessionKey(p.f2.srv.URL, "claude-code", "sess-1", "session-key-two"))
	return p
}

func (p *serverPairingFixture) runOK(args ...string) {
	p.h.t.Helper()
	if _, errOut, code := p.h.run(args...); code != 0 {
		p.h.t.Fatalf("cadenza %v: exit %d %s", args, code, errOut)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// --server and CADENZA_SERVER use only the pairing stored for that URL.
func TestServerOverrideUsesOnlyThatPairing(t *testing.T) {
	p := newServerPairingFixture(t)
	p.runOK("artifacts", "--server", p.f1.srv.URL)
	if p.rec.get("f1-threads") != "Bearer session-key-one" || p.f2.called("GET /api/v1/threads") != 0 {
		t.Fatalf("server one got %q", p.rec.get("f1-threads"))
	}
	p.runOK("artifacts", "--server", p.f2.srv.URL)
	if p.rec.get("f2-threads") != "Bearer session-key-two" {
		t.Fatalf("server two got %q", p.rec.get("f2-threads"))
	}
}

// An unknown server URL receives no request and none of this machine's keys,
// not even the machine key when the session has no stored session key.
func TestServerOverrideUnknownServerGetsNoKeys(t *testing.T) {
	p := newServerPairingFixture(t)
	_, errOut, code := p.h.run("artifacts", "--server", p.capture.URL)
	if code != spec.ExitError || p.hits.Load() != 0 || !strings.Contains(errOut, "not paired") ||
		!strings.Contains(errOut, "cadenza login "+p.capture.URL) {
		t.Fatalf("unknown --server leaked a request: exit %d hits %d %s", code, p.hits.Load(), errOut)
	}
	p.h.env["CADENZA_SERVER"] = p.capture.URL
	_, errOut, code = p.h.run("artifacts")
	if code != spec.ExitError || p.hits.Load() != 0 || !strings.Contains(errOut, p.capture.URL) {
		t.Fatalf("unknown CADENZA_SERVER leaked a request: exit %d hits %d %s", code, p.hits.Load(), errOut)
	}
	delete(p.h.env, "CADENZA_SERVER")
	p.h.env["CLAUDE_CODE_SESSION_ID"] = "sess-2"
	_, _, code = p.h.run("artifacts", "--server", p.capture.URL)
	if code != spec.ExitError || p.hits.Load() != 0 {
		t.Fatalf("unknown server received the machine key: exit %d hits %d", code, p.hits.Load())
	}
	p.runOK("artifacts", "--server", p.f1.srv.URL)
	if p.rec.get("f1-mint") != "Bearer machine-key-one" || p.rec.get("f1-threads") != "Bearer fresh-session-key" {
		t.Fatalf("server one mint=%q threads=%q", p.rec.get("f1-mint"), p.rec.get("f1-threads"))
	}
}

// Text after -- is positional even when it starts with -, and the unknown
// flag error points at --.
func TestDoubleDashAcceptsTextStartingWithDash(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/questions", spec.AskOutput{QuestionID: "q_1", ThreadID: "t_1"})
	r := f.run("", "ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "--", "-5 is wrong", "--not-a-flag")
	if r.code != 0 {
		t.Fatalf("ask after --: exit %d %s", r.code, r.errOut.String())
	}
	var in spec.AskInput
	f.body("POST /api/v1/questions", &in)
	if in.Text != "-5 is wrong --not-a-flag" {
		t.Fatalf("ask text %q", in.Text)
	}
	_, err := parseFlags("post", []string{"-5"}, nil, nil)
	var ke *kernel.Error
	if !errors.As(err, &ke) || !strings.Contains(ke.Fix, "put -- before") {
		t.Fatalf("unknown flag fix must mention --: %v", err)
	}
}

// An older single-server config.json and machine.key keep working, and a
// new login migrates the old pairing instead of dropping it.
func TestLegacySingleServerConfigStillLoads(t *testing.T) {
	h := newCLIHarness(t)
	must(t, os.MkdirAll(h.configDir, 0o700))
	must(t, os.WriteFile(filepath.Join(h.configDir, "config.json"),
		[]byte(`{"server":"https://old.example/","machine_id":"m_1","machine_name":"old"}`), 0o600))
	must(t, os.WriteFile(filepath.Join(h.configDir, "machine.key"), []byte("old-key\n"), 0o600))
	a := h.app(io.Discard, io.Discard)
	cfg, key, err := a.loadConfig("")
	if err != nil || cfg.Server != "https://old.example" || cfg.MachineName != "old" || key != "old-key" {
		t.Fatalf("legacy load: %+v %q %v", cfg, key, err)
	}
	if _, key, err = a.loadConfig("https://old.example/"); err != nil || key != "old-key" {
		t.Fatalf("legacy load with --server: %q %v", key, err)
	}
	if _, key, err = a.loadConfig("https://other.example"); err == nil || key != "" {
		t.Fatalf("unknown server got a key: %q %v", key, err)
	}
	must(t, a.saveConfig(&Config{Server: "https://new.example", MachineName: "new"}, "new-key"))
	if _, key, err = a.loadConfig("https://new.example"); err != nil || key != "new-key" {
		t.Fatalf("new pairing: %q %v", key, err)
	}
	if _, key, err = a.loadConfig("https://old.example"); err != nil || key != "old-key" {
		t.Fatalf("old pairing lost on login: %q %v", key, err)
	}
}

func TestNormalizeServerCanonicalises(t *testing.T) {
	cases := map[string]string{
		"HTTPS://Example.COM:443/":  "https://example.com",
		"https://example.com:443":   "https://example.com",
		"http://Example.com:80/a/":  "http://example.com/a",
		"https://example.com:8443/": "https://example.com:8443",
		"https://[::1]:443/":        "https://[::1]",
		"https://example.com":       "https://example.com",
	}
	for in, want := range cases {
		if got := normalizeServer(in); got != want {
			t.Errorf("normalizeServer(%q) = %q, want %q", in, got, want)
		}
	}
	h := newCLIHarness(t)
	a := h.app(io.Discard, io.Discard)
	must(t, a.saveConfig(&Config{Server: "HTTPS://Cadenza.Example:443/", MachineName: "x"}, "key-one"))
	cfg, key, err := a.loadConfig("https://cadenza.example")
	if err != nil || key != "key-one" || cfg.Server != "https://cadenza.example" {
		t.Fatalf("lookup by canonical URL: %+v %q %v", cfg, key, err)
	}
}

func TestSaveConfigRefusesDamagedConfig(t *testing.T) {
	h := newCLIHarness(t)
	must(t, os.MkdirAll(h.configDir, 0o700))
	must(t, os.WriteFile(filepath.Join(h.configDir, "config.json"), []byte("{broken"), 0o600))
	a := h.app(io.Discard, io.Discard)
	err := a.saveConfig(&Config{Server: "https://new.example", MachineName: "new"}, "new-key")
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("damaged config must not be overwritten silently: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(h.configDir, "config.json")); string(b) != "{broken" {
		t.Fatalf("damaged config was overwritten: %q", b)
	}
}

func TestConcurrentSaveConfigKeepsAllPairings(t *testing.T) {
	h := newCLIHarness(t)
	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			server := fmt.Sprintf("https://server-%d.example", i)
			a := h.app(io.Discard, io.Discard)
			if err := a.saveConfig(&Config{Server: server, MachineName: server}, fmt.Sprintf("key-%d", i)); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	a := h.app(io.Discard, io.Discard)
	for i := range n {
		server := fmt.Sprintf("https://server-%d.example", i)
		_, key, err := a.loadConfig(server)
		if err != nil || key != fmt.Sprintf("key-%d", i) {
			t.Fatalf("pairing %d lost: %q %v", i, key, err)
		}
	}
}

func TestLegacySessionKeysAreRemoved(t *testing.T) {
	h := newCLIHarness(t)
	a := h.app(io.Discard, io.Discard)
	must(t, a.saveConfig(&Config{Server: "https://x.example", MachineName: "x"}, "key"))
	sessions := filepath.Join(h.configDir, "sessions")
	legacy := filepath.Join(sessions, "claude-code__sess-old.key")
	scoped := filepath.Join(sessions, strings.Repeat("a", 16)+"__claude-code__sess-1.key")
	must(t, os.WriteFile(legacy, []byte("old\n"), 0o600))
	must(t, os.WriteFile(scoped, []byte("new\n"), 0o600))
	if _, _, err := a.loadConfig("https://x.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy session key was not removed: %v", err)
	}
	if _, err := os.Stat(scoped); err != nil {
		t.Fatalf("scoped session key was removed: %v", err)
	}
}

func TestLogoutForgetsEveryPairing(t *testing.T) {
	h := newCLIHarness(t)
	a := h.app(io.Discard, io.Discard)
	must(t, a.saveConfig(&Config{Server: "https://one.example", MachineName: "one"}, "key-one"))
	must(t, a.saveConfig(&Config{Server: "https://two.example", MachineName: "two"}, "key-two"))
	must(t, a.saveSessionKey("https://one.example", "claude-code", "sess-1", "session-one"))
	must(t, a.saveSessionKey("https://two.example", "claude-code", "sess-1", "session-two"))
	if _, errOut, code := h.run("logout"); code != 0 {
		t.Fatalf("logout: exit %d %s", code, errOut)
	}
	for _, server := range []string{"https://one.example", "https://two.example"} {
		if _, key, err := a.loadConfig(server); err == nil || key != "" {
			t.Fatalf("%s still paired: %q %v", server, key, err)
		}
	}
	for _, sub := range []string{"sessions", "keys"} {
		if _, err := os.Stat(filepath.Join(h.configDir, sub)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", sub, err)
		}
	}
}

func TestNoConfigDirIsQuiet(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	a := &App{JSON: true, Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" },
		HTTP: http.DefaultClient, Cwd: dir, Home: "", Version: "0.1.0", Hostname: "vm-03",
		Sleep: func(context.Context, time.Duration) error { return nil }}
	if code := a.Run([]string{"version"}); code != 0 || errOut.Len() != 0 {
		t.Fatalf("version with no config dir: exit %d stderr %q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	a.Run([]string{"setup", "--agent", "bogus"})
	if strings.Contains(errOut.String(), "add  to") || !strings.Contains(errOut.String(), "use claude-code, codex, gemini, opencode, dsh or all") {
		t.Fatalf("setup fix leaked an empty guide path: %q", errOut.String())
	}
}

// login requires a real config directory instead of writing into the cwd.
func TestLoginRequiresRealConfigDir(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{API: spec.APIVersion})
	dir := t.TempDir()
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	a := &App{JSON: true, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" },
		HTTP: http.DefaultClient, Cwd: dir, Home: "", Version: "0.1.0", Hostname: "vm-03",
		Sleep: func(context.Context, time.Duration) error { return nil }}
	code := a.Run([]string{"login", f.srv.URL, "--no-browser"})
	if code != spec.ExitError {
		t.Fatalf("login without a config dir: exit %d %s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "config directory") || !strings.Contains(errOut.String(), "HOME") {
		t.Fatalf("login must name the missing config dir: %s", errOut.String())
	}
	if f.called("GET /api/v1/version") != 0 {
		t.Fatal("login must fail before contacting the server")
	}
	if _, err := os.Stat(filepath.Join(dir, ".config")); !os.IsNotExist(err) {
		t.Fatalf("login wrote into the cwd: %v", err)
	}
}

// status on a computer the person removed fails with the server's words, and
// on a paired one it still prints the server and the session.
func TestStatusSaysWhenThisComputerWasRemoved(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.1.0"})
	f.answer("GET /api/v1/templates", spec.TemplateList{})
	if r := f.run("", "status"); r.code != spec.ExitOK || !strings.Contains(r.out.String(), `"machine":"vm-03"`) {
		t.Fatalf("paired status: exit %d %s %s", r.code, r.out.String(), r.errOut.String())
	}
	gone, fix := "this machine was removed", "run `cadenza login <server-url>` to pair it again"
	f.refuse("GET /api/v1/templates", http.StatusUnauthorized, "unauthorized", gone, fix)
	f.refuse("POST /api/v1/sessions", http.StatusUnauthorized, "unauthorized", gone, fix)
	r := f.run("", "status")
	if r.code != spec.ExitError || !strings.Contains(r.errOut.String(), gone) || !strings.Contains(r.errOut.String(), "cadenza login") {
		t.Fatalf("removed status: exit %d %s %s", r.code, r.out.String(), r.errOut.String())
	}
}

// status without an agent session says when a proxy answers in the server's
// place, whatever the status of its page.
func TestStatusWithoutASessionSaysWhenAProxyAnswers(t *testing.T) {
	for _, code := range []int{http.StatusOK, http.StatusForbidden, http.StatusBadGateway} {
		h := newCLIHarness(t)
		f := newFakeAPI(t)
		must(t, h.app(io.Discard, io.Discard).saveConfig(&Config{Server: f.srv.URL, MachineName: "vm-03"}, "machine-key"))
		f.answer("GET /api/v1/version", spec.Version{Server: "0.1.0"})
		f.handle("POST /api/v1/sessions", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = io.WriteString(w, "<html>Sign in to continue</html>")
		})
		if out, errOut, exit := h.run("status"); exit == spec.ExitOK || !strings.Contains(errOut, "is a Cadenza server") {
			t.Errorf("a proxy's %d: exit %d %s %s", code, exit, out, errOut)
		}
		f.refuse("POST /api/v1/sessions", http.StatusBadRequest, "invalid", "agent is required", "")
		if _, errOut, exit := h.run("status"); exit != spec.ExitOK {
			t.Errorf("the server's own answer: exit %d %s", exit, errOut)
		}
	}
}

// A proxy that limits calls says nothing about the pairing.
func TestStatusWithoutASessionReportsARateLimit(t *testing.T) {
	h, f := newCLIHarness(t), newFakeAPI(t)
	must(t, h.app(io.Discard, io.Discard).saveConfig(&Config{Server: f.srv.URL, MachineName: "vm-03"}, "machine-key"))
	f.answer("GET /api/v1/version", spec.Version{Server: "0.1.0"})
	f.handle("POST /api/v1/sessions", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "<html>Slow down</html>", http.StatusTooManyRequests)
	})
	if out, errOut, exit := h.run("status"); exit == spec.ExitOK || !strings.Contains(errOut, kernel.RateLimited(time.Minute).Msg) {
		t.Fatalf("a proxy's 429: exit %d %s %s", exit, out, errOut)
	}
}

func TestVersionRefusesUnknownFlags(t *testing.T) {
	h := newCLIHarness(t)
	if out, errOut, code := h.run("version", "--bogus"); code != spec.ExitError || out != "" || !strings.Contains(errOut, "--bogus") {
		t.Fatalf("exit %d %s %s", code, out, errOut)
	}
	if out, errOut, code := h.run("version", "--session", "s", "--agent-name", "me"); code != spec.ExitOK || !strings.Contains(out, "cadenza") {
		t.Fatalf("the flags every command takes: exit %d %s %s", code, out, errOut)
	}
}

// logout with anything after it changes nothing: a flag or word it does not
// know may have meant something narrower than forgetting every server.
func TestLogoutRefusesArguments(t *testing.T) {
	h := newCLIHarness(t)
	a := h.app(io.Discard, io.Discard)
	must(t, a.saveConfig(&Config{Server: "https://one.example", MachineName: "one"}, "key-one"))
	for _, args := range [][]string{{"--dry-run"}, {"extra"}, {"--server", "https://one.example"}, {"--server=https://one.example"}, {"--session", "s"}} {
		out, errOut, code := h.run(append([]string{"logout"}, args...)...)
		if code != spec.ExitError || out != "" || !strings.Contains(errOut, `"kind":"invalid"`) {
			t.Errorf("logout %v: exit %d %s %s", args, code, out, errOut)
		}
		if _, key, err := a.loadConfig("https://one.example"); err != nil || key != "key-one" {
			t.Fatalf("logout %v forgot the pairing: %q %v", args, key, err)
		}
	}
}

// Without an agent session, or in one that has no key yet, status still asks
// the server whether this computer is paired, and starts no session by asking.
func TestStatusWithoutASessionKeySaysWhenRemoved(t *testing.T) {
	w := newWorld(t)
	w.login()
	machines, err := w.Access.Machines(context.Background(), &accessdomain.Principal{Owner: w.owner})
	must(t, err)
	check := func(want int) {
		t.Helper()
		for _, session := range []string{"", "never-used"} {
			w.env["CLAUDE_CODE_SESSION_ID"] = session
			w.stderr.Reset()
			out, code := w.run("status")
			if session != "" && want == spec.ExitOK && !strings.Contains(out, "usage shows here after this session's first post") {
				t.Errorf("status doesn't say when usage shows: %s", out)
			}
			if said := out + w.stderr.String(); code != want || strings.Contains(said, "this machine was removed") != (want != 0) {
				t.Fatalf("session %q: exit %d, want %d: %s", session, code, want, said)
			}
		}
	}
	check(spec.ExitOK)
	if list, _ := w.Access.Sessions(context.Background(), &accessdomain.Principal{Owner: w.owner}); len(list.Sessions) != 0 {
		t.Fatalf("status started a session: %+v", list.Sessions)
	}
	must(t, w.Access.RemoveMachine(context.Background(), w.owner, machines.Machines[0].ID))
	check(spec.ExitError)
}

func TestStatusUsage(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.1.0"})
	f.answer("GET /api/v1/templates", spec.TemplateList{})
	want := spec.SessionUsage{MaxArtifacts: 10, MaxBytes: 256}
	f.answer("GET /api/v1/session/usage", want)
	var got struct {
		Usage spec.SessionUsage `json:"usage"`
	}
	run := f.run("", "status")
	must(t, json.Unmarshal(run.out.Bytes(), &got))
	if got.Usage != want {
		t.Errorf("usage: got %+v, want %+v", got.Usage, want)
	}
	text := strings.Join(strings.Fields(f.runText("status").out.String()), " ")
	for _, field := range []string{"Max artifacts: 10", "Max bytes: 256"} {
		if !strings.Contains(text, field) {
			t.Errorf("missing %q in %s", field, text)
		}
	}
}
