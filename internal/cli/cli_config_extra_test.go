package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

type cliHarness struct {
	t                         *testing.T
	dir, configDir, cwd, home string
	env                       map[string]string
	sleeps                    []time.Duration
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
	return &App{Stdin: strings.NewReader(""), Stdout: stdout, Stderr: stderr, Getenv: func(k string) string { return h.env[k] },
		HTTP: http.DefaultClient, ConfigDir: h.configDir, Cwd: h.cwd, Home: h.home, Version: "0.1.0", Hostname: "vm-03",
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
	out, code := w.run("threads")
	if code != 0 {
		t.Fatalf("threads must succeed with the key in memory: exit %d %s", code, w.stderr.String())
	}
	if !strings.Contains(out, "threads") {
		t.Fatalf("threads output: %s", out)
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
	p.f1.handle("GET /v1/threads", func(w http.ResponseWriter, r *http.Request) {
		p.rec.record("f1-threads", r)
		_ = json.NewEncoder(w).Encode(spec.ThreadList{})
	})
	p.f1.handle("POST /v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		p.rec.record("f1-mint", r)
		_, _ = io.WriteString(w, `{"session_id":"s-1","session_key":"fresh-session-key"}`)
	})
	p.f2.handle("GET /v1/threads", func(w http.ResponseWriter, r *http.Request) {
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
	p.runOK("threads", "--server", p.f1.srv.URL)
	if p.rec.get("f1-threads") != "Bearer session-key-one" || p.f2.called("GET /v1/threads") != 0 {
		t.Fatalf("server one got %q", p.rec.get("f1-threads"))
	}
	p.runOK("threads", "--server", p.f2.srv.URL)
	if p.rec.get("f2-threads") != "Bearer session-key-two" {
		t.Fatalf("server two got %q", p.rec.get("f2-threads"))
	}
}

// An unknown server URL receives no request and none of this machine's keys,
// not even the machine key when the session has no stored session key.
func TestServerOverrideUnknownServerGetsNoKeys(t *testing.T) {
	p := newServerPairingFixture(t)
	_, errOut, code := p.h.run("threads", "--server", p.capture.URL)
	if code != spec.ExitError || p.hits.Load() != 0 || !strings.Contains(errOut, "not paired") ||
		!strings.Contains(errOut, "cadenza login "+p.capture.URL) {
		t.Fatalf("unknown --server leaked a request: exit %d hits %d %s", code, p.hits.Load(), errOut)
	}
	p.h.env["CADENZA_SERVER"] = p.capture.URL
	_, errOut, code = p.h.run("threads")
	if code != spec.ExitError || p.hits.Load() != 0 || !strings.Contains(errOut, p.capture.URL) {
		t.Fatalf("unknown CADENZA_SERVER leaked a request: exit %d hits %d %s", code, p.hits.Load(), errOut)
	}
	delete(p.h.env, "CADENZA_SERVER")
	p.h.env["CLAUDE_CODE_SESSION_ID"] = "sess-2"
	_, _, code = p.h.run("threads", "--server", p.capture.URL)
	if code != spec.ExitError || p.hits.Load() != 0 {
		t.Fatalf("unknown server received the machine key: exit %d hits %d", code, p.hits.Load())
	}
	p.runOK("threads", "--server", p.f1.srv.URL)
	if p.rec.get("f1-mint") != "Bearer machine-key-one" || p.rec.get("f1-threads") != "Bearer fresh-session-key" {
		t.Fatalf("server one mint=%q threads=%q", p.rec.get("f1-mint"), p.rec.get("f1-threads"))
	}
}

// Text after -- is positional even when it starts with -, and the unknown
// flag error points at --.
func TestDoubleDashAcceptsTextStartingWithDash(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /v1/questions", spec.AskOutput{QuestionID: "q_1", ThreadID: "t_1"})
	r := f.run("", "ask", "--", "-5 is wrong", "--not-a-flag")
	if r.code != 0 {
		t.Fatalf("ask after --: exit %d %s", r.code, r.errOut.String())
	}
	var in spec.AskInput
	f.body("POST /v1/questions", &in)
	if in.Text != "-5 is wrong --not-a-flag" {
		t.Fatalf("ask text %q", in.Text)
	}
	_, err := parseFlags([]string{"-5"}, nil, nil)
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

// login requires a real config directory instead of writing into the cwd.
func TestLoginRequiresRealConfigDir(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /v1/version", spec.Version{API: spec.APIVersion})
	dir := t.TempDir()
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	a := &App{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" },
		HTTP: http.DefaultClient, Cwd: dir, Home: "", Version: "0.1.0", Hostname: "vm-03",
		Sleep: func(context.Context, time.Duration) error { return nil }}
	code := a.Run([]string{"login", f.srv.URL, "--no-browser"})
	if code != spec.ExitError {
		t.Fatalf("login without a config dir: exit %d %s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "config directory") || !strings.Contains(errOut.String(), "HOME") {
		t.Fatalf("login must name the missing config dir: %s", errOut.String())
	}
	if f.called("GET /v1/version") != 0 {
		t.Fatal("login must fail before contacting the server")
	}
	if _, err := os.Stat(filepath.Join(dir, ".config")); !os.IsNotExist(err) {
		t.Fatalf("login wrote into the cwd: %v", err)
	}
}
