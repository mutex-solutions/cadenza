package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// keyServer takes only the newest session key, as the real server does. The
// first calls refused wait for each other, so that many commands ask for a
// new key at the same moment.
type keyServer struct {
	*fakeAPI
	mu     sync.Mutex
	minted int
}

func newKeyServer(t *testing.T, together int) *keyServer {
	s := &keyServer{fakeAPI: newFakeAPI(t)}
	var refused sync.WaitGroup
	refused.Add(together)
	s.handle("POST /api/v1/sessions", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.minted++
		_ = json.NewEncoder(w).Encode(spec.SessionKeyOutput{SessionKey: s.newest()})
	})
	s.handle("GET /api/v1/templates", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer old" {
			refused.Done()
			refused.Wait()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.minted == 0 || r.Header.Get("Authorization") != "Bearer "+s.newest() {
			writeFakeError(w, http.StatusUnauthorized, "unauthorized", "unknown session key", "")
			return
		}
		_ = json.NewEncoder(w).Encode(spec.TemplateList{})
	})
	return s
}

func (s *keyServer) newest() string { return fmt.Sprintf("key-%d", s.minted) }

// Commands of one session that need a new key at the same moment share one:
// each new key ends the one before it.
func TestCommandsAtOnceShareOneNewKey(t *testing.T) {
	const commands = 8
	s := newKeyServer(t, commands)
	a, _, _ := fakeApp(t)
	errs := make(chan error, commands)
	for range commands {
		c := &client{a: a, server: s.srv.URL, machineKey: "machine-key", sess: agentSession{Agent: "x", ID: "s-1"}, sessionKey: "old"}
		go func() { errs <- c.call(context.Background(), "templates", nil, nil, nil, &spec.TemplateList{}) }()
	}
	for range commands {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	if s.minted != 1 {
		t.Errorf("%d commands asked for %d new keys, want one", commands, s.minted)
	}
}

// roundTrip answers calls without a network.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// While another command is still getting the session's key, this one asks for
// none, however long that takes: a second key would end the first.
func TestASlowRenewalIsNotDoubled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		minted := 0
		a.HTTP = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
			minted++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"session_key":"second"}`))}, nil
		})}
		const server = "https://one.example"
		unlock, err := a.lockSessionKey(t.Context(), server, "x", "s-1")
		must(t, err)
		defer unlock()
		c := &client{a: a, server: server, machineKey: "machine-key", sess: agentSession{Agent: "x", ID: "s-1"}, sessionKey: "old"}
		if _, err := c.renew(t.Context()); !kernel.Is(err, kernel.KindUnavailable) {
			t.Errorf("renewing meanwhile: %v", err)
		}
		if minted != 0 {
			t.Errorf("asked for %d more keys", minted)
		}
	})
}

// A folder an older release's killed command left as its lock holds up nobody.
func TestAnOldLockFolderHoldsUpNobody(t *testing.T) {
	dir := t.TempDir()
	must(t, os.Mkdir(filepath.Join(dir, ".config.lock"), 0o700))
	unlock, err := lockConfig(dir)
	must(t, err)
	unlock()
}

// Session ids that differ only in special characters keep their own keys.
func TestSessionIDsWithSpecialCharactersKeepTheirOwnKeys(t *testing.T) {
	a, _, _ := fakeApp(t)
	for _, id := range []string{"a/b", "a_b", "a:b"} {
		if err := a.saveSessionKey("https://one.example", "x", id, "key of "+id); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"a/b", "a_b", "a:b"} {
		if got := a.loadSessionKey("https://one.example", "x", id); got != "key of "+id {
			t.Errorf("%s has %q", id, got)
		}
	}
}

// An answer that isn't Cadenza's, such as a proxy's empty 200 or its sign-in
// page, is an error that names the server.
func TestAnswersThatAreNotCadenzasFail(t *testing.T) {
	for name, body := range map[string]string{"empty": "", "web page": "<html>Sign in</html>"} {
		f := newFakeAPI(t)
		f.handle("GET /api/v1/artifacts", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
		r := f.run("", "list")
		if r.code == spec.ExitOK || r.out.Len() > 0 || !strings.Contains(r.errOut.String(), "check that "+f.srv.URL+" is a Cadenza server") {
			t.Errorf("%s: exit %d, out %q, err %q", name, r.code, r.out.String(), r.errOut.String())
		}
	}
}

// A damaged config.json is told before login asks for an approval, with a
// fix that works.
func TestLoginSaysTheConfigIsDamagedFirst(t *testing.T) {
	f := newFakeAPI(t)
	a, _, errOut := fakeApp(t)
	if err := os.MkdirAll(a.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.ConfigDir, "config.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"status"}, {"login", f.srv.URL}} {
		errOut.Reset()
		if code := a.Run(args); code != spec.ExitError || !strings.Contains(errOut.String(), "fix or delete it") {
			t.Errorf("%v: exit %d %s", args, code, errOut.String())
		}
	}
	if n := f.called("POST /api/v1/pair"); n != 0 {
		t.Errorf("login asked for %d codes though it can't save the pairing", n)
	}
}

// Words and values a command doesn't know are refused with the command's own
// name, and change nothing.
func TestUnknownWordsAreRefused(t *testing.T) {
	f := newFakeAPI(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"setup", "x"}, "setup takes no arguments"},
		{[]string{"add-template"}, "cadenza add-template ./template.json"},
		{[]string{"ask", "Ship?", "--review=maybe"}, "--review is a switch"},
	} {
		r := f.run("", c.args...)
		if r.code != spec.ExitError || !strings.Contains(r.errOut.String(), c.want) {
			t.Errorf("%v: exit %d %s", c.args, r.code, r.errOut.String())
		}
		if strings.Contains(r.errOut.String(), "make-template") {
			t.Errorf("%v names a command that is gone: %s", c.args, r.errOut.String())
		}
	}
}
