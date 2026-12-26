package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// fakeAPI is a scripted Cadenza server: each route answers what the test
// set, and every call and body is recorded.
type fakeAPI struct {
	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	routes map[string]http.HandlerFunc
	calls  []string
	bodies map[string][]byte
}

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{t: t, routes: map[string]http.HandlerFunc{}, bodies: map[string][]byte{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.calls = append(f.calls, key)
		f.bodies[key] = body
		h := f.routes[key]
		f.mu.Unlock()
		if h == nil {
			writeFakeError(w, http.StatusNotFound, "not_found", "no route "+key, "")
			return
		}
		h(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// answer makes route answer v as JSON.
func (f *fakeAPI) answer(route string, v any) {
	f.handle(route, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	})
}

// refuse makes route answer an error of kind with fix.
func (f *fakeAPI) refuse(route string, status int, kind, msg, fix string) {
	f.handle(route, func(w http.ResponseWriter, _ *http.Request) { writeFakeError(w, status, kind, msg, fix) })
}

func (f *fakeAPI) handle(route string, h http.HandlerFunc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[route] = h
}

func (f *fakeAPI) called(route string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == route {
			n++
		}
	}
	return n
}

func (f *fakeAPI) body(route string, v any) {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := json.Unmarshal(f.bodies[route], v); err != nil {
		f.t.Fatalf("%s body %q: %v", route, f.bodies[route], err)
	}
}

func writeFakeError(w http.ResponseWriter, status int, kind, msg, fix string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(spec.Error{Error: spec.ErrorBody{Kind: kind, Message: msg, Fix: fix}})
}

// fakeRun runs the CLI paired with f, with a session key already minted.
type fakeRun struct {
	out, errOut bytes.Buffer
	code        int
	cwd         string
}

func (f *fakeAPI) run(stdin string, args ...string) *fakeRun { return f.runAs(true, stdin, args...) }

// runText runs the CLI for a person, without --json.
func (f *fakeAPI) runText(args ...string) *fakeRun { return f.runAs(false, "", args...) }

func (f *fakeAPI) runAs(asJSON bool, stdin string, args ...string) *fakeRun {
	f.t.Helper()
	dir := f.t.TempDir()
	res := &fakeRun{cwd: filepath.Join(dir, "work")}
	env := map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1", noGuideRefreshEnv: "1"}
	a := &App{JSON: asJSON, Stdin: strings.NewReader(stdin), Stdout: &res.out, Stderr: &res.errOut, Getenv: func(k string) string { return env[k] },
		HTTP: http.DefaultClient, ConfigDir: filepath.Join(dir, "config"), Cwd: res.cwd, Home: filepath.Join(dir, "home"), Version: "0.1.0"}
	if err := a.saveConfig(&Config{Server: f.srv.URL, MachineName: "vm-03"}, "machine-key"); err != nil {
		f.t.Fatal(err)
	}
	if err := a.saveSessionKey(f.srv.URL, "claude-code", "sess-1", "session-key"); err != nil {
		f.t.Fatal(err)
	}
	res.code = a.Run(args)
	return res
}

// waitUntilLeft holds a call until its caller goes; it closes began first.
func waitUntilLeft(began chan struct{}) http.HandlerFunc {
	return func(_ http.ResponseWriter, r *http.Request) {
		close(began)
		<-r.Context().Done()
	}
}
