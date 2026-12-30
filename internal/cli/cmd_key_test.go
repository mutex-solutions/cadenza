package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const keyTestServer = "https://cadenza.example" // as in exampleValues

// keyHome is a computer with a session, the command switched on and a server
// that is no more than a function.
type keyHome struct {
	*App
	out, errOut bytes.Buffer
	features    []string // the server's

	mu    sync.Mutex
	calls []string // to the server, each with its body, but for the question for its features
}

func newKeyHome(t *testing.T, server http.RoundTripper) *keyHome {
	t.Helper()
	h := &keyHome{features: []string{spec.FeatureAgentKeys}}
	dir := t.TempDir()
	env := map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1", "CADENZA_AGENT_KEYS": "on", noGuideRefreshEnv: "1"}
	h.App = &App{Stdin: strings.NewReader(""), Stdout: &h.out, Stderr: &h.errOut, Getenv: func(k string) string { return env[k] },
		ConfigDir: filepath.Join(dir, "config"), Cwd: dir, Home: dir, Version: "0.1.0",
		Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() }}
	h.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/version" {
			return jsonAnswer(http.StatusOK, spec.Version{Features: h.features}), nil
		}
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		h.mu.Lock()
		h.calls = append(h.calls, r.Method+" "+r.URL.Path+" "+string(body))
		h.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer session-key" {
			t.Errorf("%s without the session's key", r.URL.Path)
		}
		return server.RoundTrip(r)
	})}
	if err := h.saveConfig(&Config{Server: keyTestServer, MachineName: "vm-03"}, "machine-key"); err != nil {
		t.Fatal(err)
	}
	if err := h.saveSessionKey(keyTestServer, "claude-code", "sess-1", "session-key"); err != nil {
		t.Fatal(err)
	}
	h.keys.on = true
	return h
}

// key runs the command as a shell does, and gives its exit code.
func (h *keyHome) key(t *testing.T, args ...string) int {
	t.Helper()
	return h.Run(append([]string{"key"}, args...))
}

func (h *keyHome) called(path string) (bodies []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.calls {
		if _, body, ok := strings.Cut(c, " "+path+" "); ok {
			bodies = append(bodies, body)
		}
	}
	return bodies
}

func jsonAnswer(status int, v any) *http.Response {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(b))}
}

// stateServer answers every call about keys: this computer's names, and state.
func stateServer(state string, warned keywire.Admin) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/key-context" {
			return jsonAnswer(http.StatusOK, keywire.Context{Server: keyTestServer, Account: "o_1", Machine: "m_1"}), nil
		}
		return jsonAnswer(http.StatusOK, spec.KeyStateWarned{State: state, Warned: warned}), nil
	}
}

func refusing(status int, kind, reason string) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return stateServer("", "no")(r)
		}
		return jsonAnswer(status, spec.Error{Error: spec.ErrorBody{Kind: kind, Reason: reason, Message: "the server says no", Fix: "do as it says"}}), nil
	}
}

// scripted is a helper that answers by the message, and remembers each and
// whether its connection is over.
type scripted struct {
	keytest.Handler
	say map[string]keywire.Reply
	on  map[string]func(ctx context.Context) // called before the answer

	mu    sync.Mutex
	asked []keywire.Control
	conn  context.Context // that asked
}

// keyWaits is the line that says where the person answers aHelper's request.
var keyWaits = "waiting for your human, up to ten minutes: " + keyTestServer + "/settings/agent-keys/" + exampleValues()["id"].(string) + "\n"

// aHelper has a paired computer without a warning, whose person sends a key.
func aHelper() *scripted {
	v := exampleValues()
	return &scripted{on: map[string]func(context.Context){}, say: map[string]keywire.Reply{
		"hello": {OK: true, Paired: true, Helper: v["helper"].(string), Admin: "no"},
		"ask":   {OK: true, ID: v["id"].(string), Request: v["request"].(string), Sig: v["request_sig"].(string)},
		"wait":  {OK: true, Pass: v["pass"].(string), Issuer: v["issuer"].(string), Deadline: 1, Admin: "no"},
		"pair":  {OK: true, Statement: v["pair"].(string), Sig: v["pair_sig"].(string)},
		"end":   {OK: true, Why: "exit"}, "open": {Why: "closed"},
	}}
}

func (s *scripted) Do(ctx context.Context, m keywire.Control) keywire.Reply {
	s.mu.Lock()
	s.asked = append(s.asked, m)
	if m.Op == "ask" {
		s.conn = ctx
	}
	do := s.on[m.Op]
	s.mu.Unlock()
	if do != nil {
		do(ctx)
	}
	return s.say[m.Op]
}

func (s *scripted) ops() (ops []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.asked {
		ops = append(ops, m.Op)
	}
	return ops
}

// left fails unless the connection that asked closes: only that ends a
// request at the helper.
func (s *scripted) left(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	conn := s.conn
	s.mu.Unlock()
	if conn == nil {
		return
	}
	select {
	case <-conn.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the connection that asked is still open")
	}
}

// signedWith is the example's request with another warning in it.
func signedWith(t *testing.T, admin keywire.Admin) string {
	t.Helper()
	r, err := keywire.ParseRequest([]byte(exampleValues()["request"].(string)))
	if err != nil {
		t.Fatal(err)
	}
	r.Admin = admin
	body, err := keywire.EncodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// sessionSteps is the first story, with only the session's calls to routes.
func sessionSteps(request string, routes ...string) keytest.Story {
	s := keytest.StoryNamed("a key, from pairing to the end")
	s.Steps = slices.DeleteFunc(slices.Clone(s.Steps), func(c keytest.Call) bool {
		return c.Who != keytest.WhoSession || !slices.Contains(routes, c.Route) || c.Route == "key-ask" && c.Send["request"] != request
	})
	return s
}

func TestKeyPairPlaysTheTalkAndTheStory(t *testing.T) {
	v, id := exampleValues(), keytest.NewIdentity(1)
	talk := keytest.TalkNamed("pairing")
	talk.Steps = append(slices.Clone(talk.Steps[:1]), talk.Steps[3])
	helper, server := talk.Helper(v), sessionSteps("", "key-context", "key-helper-pair").Server(v, id.Public())
	handlerAt(t, helper)
	h := newKeyHome(t, server)
	if code := h.key(t, "pair"); code != 0 {
		t.Errorf("exit %d: %s", code, &h.errOut)
	}
	if err := errors.Join(helper.Done(), server.Done()); err != nil {
		t.Error(err)
	}
	if !strings.Contains(h.out.String(), "cadenza-keyhelper words") || h.errOut.Len() != 0 {
		t.Errorf("said %q, %q", &h.out, &h.errOut)
	}
}

func TestKeyPairSaysWhatIsNext(t *testing.T) {
	for state, want := range map[string]string{"pending": "cadenza-keyhelper words", "approved": "cadenza key use npm", "blocked": "without the key"} {
		handlerAt(t, aHelper())
		h := newKeyHome(t, stateServer(state, "no"))
		h.JSON = true
		var out map[string]string
		if code := h.key(t, "pair"); code != 0 || json.Unmarshal(h.out.Bytes(), &out) != nil || out["state"] != state || !strings.Contains(out["next"], want) {
			t.Errorf("%s: exit %d, %q, %q", state, code, &h.out, &h.errOut)
		}
	}
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("all is well", "no")) // a word no server has
	if code := h.key(t, "pair"); code != spec.ExitUnreachable || h.out.Len() != 0 {
		t.Errorf("an unknown state: exit %d, %q", code, &h.out)
	}
}

// The warning is said when pairing too, from the helper or the server.
func TestKeyPairWarns(t *testing.T) {
	for _, c := range []struct {
		hello, warned keywire.Admin
		want          string
	}{{"yes", "no", "run as an administrator"}, {"no", "unknown", "could not check this computer"}} {
		helper := aHelper()
		helper.say["hello"] = keywire.Reply{OK: true, Admin: c.hello}
		handlerAt(t, helper)
		h := newKeyHome(t, stateServer("pending", c.warned))
		if code := h.key(t, "pair"); code != 0 || !strings.HasPrefix(h.errOut.String(), "warning: ") || !strings.Contains(h.errOut.String(), c.want) {
			t.Errorf("%+v: exit %d, %q", c, code, &h.errOut)
		}
	}
}

func TestKeyPairRefused(t *testing.T) {
	for why, want := range map[string]string{"not_https": "https address", "paired": "cadenza-keyhelper reset", "failed": "disk is full", "other": "disk is full"} {
		helper := aHelper()
		helper.say["pair"] = keywire.Reply{Why: why}
		handlerAt(t, helper)
		h := newKeyHome(t, stateServer("pending", "no"))
		if code := h.key(t, "pair"); code == 0 || !strings.Contains(h.errOut.String(), want) || h.called("/api/v1/key-helpers") != nil {
			t.Errorf("%s: exit %d, %q, sent %q", why, code, &h.errOut, h.called("/api/v1/key-helpers"))
		}
	}
	handlerAt(t, aHelper())
	h := newKeyHome(t, refusing(http.StatusConflict, "conflict", kernel.ReasonPaired))
	if code := h.key(t, "pair"); code != spec.ExitError || !strings.Contains(h.errOut.String(), "do as it says") {
		t.Errorf("the server refuses: exit %d, %q", code, &h.errOut)
	}
}

// losing loses the first answers to a POST.
func losing(times int, server roundTrip) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			if times--; times >= 0 {
				return nil, errors.New("connection reset")
			}
		}
		return server(r)
	}
}

func TestKeyPairSendsALostStatementAgain(t *testing.T) {
	helper := aHelper()
	handlerAt(t, helper)
	h := newKeyHome(t, losing(2, stateServer("pending", "no")))
	code, sent := h.key(t, "pair"), h.called("/api/v1/key-helpers")
	if code != 0 || len(sent) != 3 || sent[0] != sent[1] || sent[1] != sent[2] {
		t.Errorf("exit %d, sent %q", code, sent)
	}
	if ops := helper.ops(); !slices.Equal(ops, []string{"hello", "pair"}) {
		t.Errorf("the helper was asked %q", ops)
	}
	handlerAt(t, aHelper())
	h = newKeyHome(t, losing(9, stateServer("pending", "no")))
	if code := h.key(t, "pair"); code != spec.ExitUnreachable || len(h.called("/api/v1/key-helpers")) != 3 {
		t.Errorf("all lost: exit %d after %d calls", code, len(h.called("/api/v1/key-helpers")))
	}
}

func TestKeyStatus(t *testing.T) {
	const yes = "warning: agents on this computer run as an administrator and can take the key\n"
	for about, c := range map[string]struct {
		hello          keywire.Reply
		code           int
		out, notOut    string
		errOut, notErr string
	}{
		"paired":     {keywire.Reply{OK: true, Paired: true, Helper: "0123456789abcdef", Admin: "no"}, 0, "0123456789abcdef", "cadenza key pair", "", "warning"},
		"not paired": {keywire.Reply{OK: true, Helper: "0123456789abcdef", Admin: "yes"}, 0, "cadenza key pair", "", yes, ""},
		"a refusal":  {keywire.Reply{Why: "failed"}, spec.ExitUnreachable, "", "helper", "cadenza-keyhelper allow", ""},
	} {
		helper := aHelper()
		helper.say["hello"] = c.hello
		handlerAt(t, helper)
		h := newKeyHome(t, stateServer("", ""))
		code, out, errOut := h.key(t, "status"), h.out.String(), h.errOut.String()
		if code != c.code || !strings.Contains(out, c.out) || c.notOut != "" && strings.Contains(out, c.notOut) ||
			!strings.Contains(errOut, c.errOut) || c.notErr != "" && strings.Contains(errOut, c.notErr) {
			t.Errorf("%s: exit %d, %q, %q", about, code, out, errOut)
		}
		if len(h.calls) != 0 {
			t.Errorf("%s: the server was asked %q", about, h.calls)
		}
	}
	keySocketPath = filepath.Join(t.TempDir(), "none")
	h := newKeyHome(t, stateServer("", ""))
	if code := h.key(t, "status"); code != spec.ExitUnreachable || !strings.Contains(h.errOut.String(), "cadenza-keyhelper allow") {
		t.Errorf("without a helper: exit %d, %q", code, &h.errOut)
	}
}

// Where no key helper can be installed, every use of the command ends at once:
// nobody is asked, no program starts, and no advice is given that can't be
// followed there.
func TestKeyCommandWithoutAHelperForTheSystem(t *testing.T) {
	if keywire.SocketPath("windows") != "" {
		t.Error("there is a key helper for Windows: its tests are skipped there")
	}
	old := keySocketPath
	t.Cleanup(func() { keySocketPath = old })
	keySocketPath = ""
	for _, args := range [][]string{{"status"}, {"pair"}, {"use", "npm", "--", "no-such-program"}} {
		h := newKeyHome(t, stateServer("", ""))
		if code := h.key(t, args...); code != spec.ExitUnreachable || h.out.Len() != 0 || len(h.calls) != 0 {
			t.Errorf("%q: exit %d, %q, asked %q", args, code, &h.out, h.calls)
		}
		if said := h.errOut.String(); !strings.Contains(said, "doesn't work on this system") || !strings.Contains(said, "carry on without the key") || strings.Contains(said, "install") {
			t.Errorf("%q: %s", args, said)
		}
	}
}

func TestKeyHelp(t *testing.T) {
	for _, args := range [][]string{{}, {"--help"}, {"help"}, {"help", "use"}, {"use", "-h"}, {"use", "npm", "--help", "--", "npm"}, {"pair", "--help"}} {
		h := newKeyHome(t, stateServer("", ""))
		if code := h.key(t, args...); code != 0 || h.out.String() != keyHelp || h.errOut.Len() != 0 || len(h.calls) != 0 {
			t.Errorf("%q: exit %d, %q, %q, %q", args, code, &h.out, &h.errOut, h.calls)
		}
	}
	for _, p := range keywire.Profiles() {
		if !strings.Contains(keyHelp, "Profiles: "+p.Name) {
			t.Errorf("help doesn't name the profile %s", p.Name)
		}
	}
}

// A mistake in the command is found before the helper, the server or the
// person hears of it.
func TestKeyMistakesAskNobody(t *testing.T) {
	helper := aHelper()
	handlerAt(t, helper)
	for _, args := range [][]string{
		{"us"}, {"pair", "x"}, {"status", "--"}, {"pair", "--", "npm"}, {"use"}, {"use", "npm"}, {"use", "npm", "npm", "ci"}, {"use", "npm", "--"},
		{"use", "--", "npm"}, {"use", "npm", "github", "--", "go"}, {"use", "github", "--", "go", "version"}, {"use", "npm", "--", "no-such-program"},
		{"use", "npm", "--key", "x", "--", "go"}, {"use", "npm", "--why", strings.Repeat("a", keySaysSize+1), "--", "go"},
		{"use", "npm", "--task", "a\nb", "--", "go"}, {"use", "npm", "--task", "a\u202eb", "--", "go"}, {"use", "npm", "--why", "\xff", "--", "go"},
		{"use", "npm", "--session", "s", "--agent-name", "\x1b[2J", "--", "go"},
	} {
		h := newKeyHome(t, stateServer("", ""))
		if err := h.saveSessionKey(keyTestServer, "\x1b[2j", "s", "session-key"); err != nil {
			t.Fatal(err)
		}
		if code := h.key(t, args...); code != spec.ExitError || !strings.Contains(h.errOut.String(), "fix: ") {
			t.Errorf("%q: exit %d, %q", args, code, &h.errOut)
		}
		if len(h.calls)+len(helper.ops()) != 0 {
			t.Errorf("%q: asked %q and %q", args, h.calls, helper.ops())
		}
	}
}

// With an older server, or off on either side, the finished command is as
// unknown as before and leaves the helper alone.
func TestKeyCommandStaysUnknownWhileOff(t *testing.T) {
	helper := aHelper()
	handlerAt(t, helper)
	for about, c := range map[string]struct {
		set      string
		features []string
		code     int
	}{"both on": {"on", []string{spec.FeatureAgentKeys}, 0}, "an older server": {"on", spec.ServerFeatures(), 1}, "off here": {"", []string{spec.FeatureAgentKeys}, 1}} {
		h := newKeyHome(t, stateServer("", ""))
		h.features = c.features
		getenv := h.Getenv
		h.Getenv = func(k string) string {
			if k == "CADENZA_AGENT_KEYS" {
				return c.set
			}
			return getenv(k)
		}
		before := len(helper.ops())
		if code := h.Run([]string{"key", "status"}); code != c.code || (len(helper.ops()) > before) != (c.code == 0) {
			t.Errorf("%s: exit %d, %q, the helper heard %q", about, code, &h.errOut, helper.ops())
		}
		if off := strings.Contains(h.errOut.String(), `Unknown command "key"`); off != (c.code != 0) {
			t.Errorf("%s: %q", about, &h.errOut)
		}
	}
}

var npmEnv = keywire.Profiles()[0]

func TestKeyEnvironmentHasNothingBesideIt(t *testing.T) {
	shell := []string{"PATH=/bin", "NO_PROXY=*", "no_proxy=registry.npmjs.org", "No_Proxy=*", "HTTPS_PROXY=http://other", "Https_Proxy=http://other",
		"NPM_CONFIG_NOPROXY=registry.npmjs.org", "npm_config_ignore-scripts=false", "NPM_CONFIG_IGNORE_SCRIPTS=false", "NPM_CONFIG_HTTPS-PROXY=http://other",
		"npm_config_cafile=/other", "SSL_CERT_FILE=/other", "NPM_TOKEN=an older one", "NODE_OPTIONS=--no-warnings", "npm_config_registry=https://registry.npmjs.org/", "EMPTY=", "=C:=x"}
	want := []string{"PATH=/bin", "npm_config_registry=https://registry.npmjs.org/", "EMPTY=", "=C:=x",
		"CURL_CA_BUNDLE=/certs", "HTTPS_PROXY=http://127.0.0.1:1", "NODE_EXTRA_CA_CERTS=/certs", "NODE_OPTIONS=--require=/node --no-warnings", "NPM_TOKEN=pass", "SSL_CERT_FILE=/certs",
		"https_proxy=http://127.0.0.1:1", "npm_config_//registry.npmjs.org/:_authToken=pass", "npm_config_cafile=/certs",
		"npm_config_https_proxy=http://127.0.0.1:1", "npm_config_ignore_scripts=true", "npm_config_maxsockets=4", "npm_config_noproxy=none.invalid"}
	before := slices.Clone(shell)
	if got := keyEnv(shell, npmEnv, "http://127.0.0.1:1", "/certs", "/node", "pass"); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Equal(shell, before) {
		t.Error("the shell's own environment changed")
	}
}

func FuzzKeyEnvironment(f *testing.F) {
	for _, s := range []string{"NO_PROXY=*", "npm-config-noproxy=x", "PATH=/bin", "", "=", "NPM_CONFIG_//registry.npmjs.org/:_AUTHTOKEN=x", "NODE_OPTIONS=--no-warnings"} {
		f.Add(s)
	}
	alone := keyEnv(nil, npmEnv, "adapter", "certs", "node", "pass")
	f.Fuzz(func(t *testing.T, line string) {
		got := keyEnv([]string{line}, npmEnv, "adapter", "certs", "node", "pass")
		name, value, _ := strings.Cut(line, "=")
		folded := strings.ToLower(strings.ReplaceAll(name, "-", "_"))
		clash := folded == "no_proxy" || slices.ContainsFunc(alone, func(s string) bool {
			set, _, _ := strings.Cut(s, "=")
			return strings.ToLower(set) == folded
		})
		want := alone
		if !clash {
			want = append([]string{line}, alone...)
		}
		if name == "NODE_OPTIONS" && value != "" {
			want = slices.Clone(alone)
			want[slices.Index(want, "NODE_OPTIONS=--require=node")] += " " + value // the only one that is kept beside ours
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%q: %q", line, got)
		}
	})
}
