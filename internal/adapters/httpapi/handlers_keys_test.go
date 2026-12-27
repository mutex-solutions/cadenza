package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// keyHarness is a server that answers the calls about keys, with a computer,
// an agent's session on it and its owner signed in.
type keyHarness struct {
	*harness
	svc           *keyuse.Service
	person, agent string
	context       keywire.Context
	helper        *keytest.Identity
}

func newKeyHarness(t *testing.T) *keyHarness {
	h := newHarness(t)
	k := &keyHarness{harness: h, helper: keytest.NewIdentity(7)}
	k.svc = keyuse.NewService(keyuse.Deps{Store: h.Store.Keys(), Clock: h.Clock, Server: h.BaseURL})
	h.API.MountKeys(httpapi.NewKeyCalls(k.svc))
	_, k.person = h.Owner(t)
	k.agent, _ = h.Session(t, h.Machine(t, "Studio"), "asker")
	h.mustCall(t, "GET", "/api/v1/key-context", k.agent, nil, &k.context)
	return k
}

// raw makes a call and gives back the answer as it is.
func (k *keyHarness) raw(t *testing.T, method, path, token string, body []byte) (int, []byte) {
	t.Helper()
	var in io.Reader
	if body != nil {
		in = bytes.NewReader(body)
	}
	r := httptest.NewRequest(method, path, in)
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	k.API.ServeHTTP(w, r)
	return w.Code, w.Body.Bytes()
}

func (k *keyHarness) tokens() map[string]string {
	return map[string]string{keytest.WhoOwner: k.person, keytest.WhoSession: k.agent}
}

// allow pairs the helper and allows it, over the server's own calls.
func (k *keyHarness) allow(t *testing.T, v keytest.Values) {
	t.Helper()
	k.mustCall(t, "POST", "/api/v1/key-helpers", k.agent, keywire.Post{Statement: v["pair"].(string), Sig: v["pair_sig"].(string)}, nil)
	k.mustCall(t, "POST", "/api/v1/key-helpers/"+k.context.Machine+"/approve", k.person,
		spec.Approve{Helper: k.helper.ID(), Round: 1, Warn: keywire.AdminNo}, nil)
}

// Every story the helper, the CLI and the apps were tested with is what the
// server really says.
func TestKeyStories(t *testing.T) {
	for _, story := range keytest.Stories() {
		t.Run(story.Name, func(t *testing.T) {
			k := newKeyHarness(t)
			v, _ := keytest.Example(k.helper, k.context, k.Clock.Now(), story)
			if story.Allowed {
				k.allow(t, v)
			}
			// Another device of the owner has a sign-in of its own.
			_, other := k.Owner(t)
			if err := story.Replay(v, func(c keytest.Call) (int, []byte) {
				token := k.tokens()[c.Who]
				if c.Who == keytest.WhoOwner && c.From == keytest.FromOther {
					token = other
				}
				var body []byte
				if c.Send != nil {
					body, _ = json.Marshal(c.Send)
				}
				return k.raw(t, c.Method, c.Path, token, body)
			}); err != nil {
				t.Error(err)
			}
		})
	}
}

// An agent without a helper beside it, as in the cloud, has only its session
// key: it gets no key for a program, and no tool that asks for one.
func TestAgentWithoutAHelperGetsNoKey(t *testing.T) {
	k := newKeyHarness(t)
	v, _ := keytest.Example(k.helper, k.context, k.Clock.Now(), keytest.StoryNamed("refused"))
	code, e := k.call(t, "POST", "/api/v1/key-requests", k.agent, keyBody(v, spec.Endpoint{Name: "key-ask"}), nil)
	if code != http.StatusConflict || e.Reason != kernel.ReasonNotPaired {
		t.Errorf("asking: %d %+v", code, e)
	}
	for _, name := range mcptools.ToolNames(true) {
		if strings.Contains(name, "key") {
			t.Errorf("remote agents have the tool %s", name)
		}
	}
}

// keyBody is the body of a call as its right caller would send it.
func keyBody(v keytest.Values, e spec.Endpoint) any {
	switch e.Name {
	case "key-helper-pair":
		return keywire.Post{Statement: v["pair"].(string), Sig: v["pair_sig"].(string)}
	case "key-ask":
		return keywire.Post{Request: v["request"].(string), Sig: v["request_sig"].(string)}
	case "key-helper-approve":
		return spec.Approve{Helper: v["helper"].(string), Round: 1, Warn: keywire.AdminNo}
	case "key-helper-block":
		return spec.KeyHelperBlock{Helper: v["helper"].(string)}
	case "key-answer":
		return spec.Answer{Sealed: v["sealed"].(string), SeenWarn: keywire.AdminNo}
	case "key-check", "key-end":
		return keywire.Post{Statement: v["check"].(string), Sig: v["check_sig"].(string)}
	}
	return nil
}

// A call with everything right but the caller changes nothing: an agent can't
// make the owner's, the owner not an agent's, and another account finds nothing.
func TestKeyCallsOfTheWrongCaller(t *testing.T) {
	k := newKeyHarness(t)
	story := keytest.StoryNamed("refused")
	v, _ := keytest.Example(k.helper, k.context, k.Clock.Now(), story)
	k.allow(t, v)
	k.mustCall(t, "POST", "/api/v1/key-requests", k.agent, keyBody(v, spec.Endpoint{Name: "key-ask"}), nil)
	_, member := k.Person(t, "chi")
	machineKey := k.Machine(t, "other")
	otherAgent, _ := k.Session(t, machineKey, "elsewhere")
	path := strings.NewReplacer("{machine}", k.context.Machine, "{id}", v["id"].(string))
	try := func(who, token string, e spec.Endpoint, want ...int) {
		t.Helper()
		var body []byte
		if in := keyBody(v, e); in != nil {
			body, _ = json.Marshal(in)
		}
		code, got := k.raw(t, e.Method, path.Replace(e.Path), token, body)
		for _, w := range want {
			if code == w {
				return
			}
		}
		t.Errorf("%s calls %s: %d %s, want %v", who, e.Name, code, got, want)
	}
	for _, e := range spec.KeyEndpoints {
		switch e.Auth {
		case spec.AuthOwner:
			try("an agent", k.agent, e, http.StatusForbidden)
			try("a computer", machineKey, e, http.StatusForbidden)
			if strings.Contains(e.Path, "{") {
				try("another account", member, e, http.StatusNotFound)
			}
		case spec.AuthSession:
			try("a person", k.person, e, http.StatusForbidden)
			try("a computer", machineKey, e, http.StatusForbidden)
			if e.Input != nil {
				try("an agent of another computer", otherAgent, e, http.StatusBadRequest)
			}
		}
		try("nobody", "", e, http.StatusUnauthorized, http.StatusOK, http.StatusForbidden)
	}
	var row spec.KeyRequestRow
	k.mustCall(t, "GET", path.Replace("/api/v1/key-requests/{id}"), k.person, nil, &row)
	if row.State != "waiting" || row.Mine {
		t.Errorf("after all that the request is %+v", row)
	}
	var list spec.KeyRequestList
	k.mustCall(t, "GET", "/api/v1/key-requests", member, nil, &list)
	if len(list.Requests) != 0 || list.Requests == nil {
		t.Errorf("another account's list: %+v, want an empty one", list)
	}
}

// The handlers ask themselves who calls, whatever let the call in.
func TestKeyHandlersCheckTheCaller(t *testing.T) {
	k := newKeyHarness(t)
	calls := httpapi.NewKeyCalls(k.svc)
	owner := &accessdomain.Principal{Role: accessdomain.RoleOwner, Owner: "o_1", DeviceID: "d_1"}
	callers := map[string]*accessdomain.Principal{
		"nobody": nil, "the owner": owner,
		"a computer":                   {Role: accessdomain.RoleMachine, Owner: "o_1", MachineID: "m_1"},
		"a computer with a session":    {Role: accessdomain.RoleMachine, Owner: "o_1", MachineID: "m_1", SessionID: "s_1"},
		"a session":                    {Role: accessdomain.RoleSession, Owner: "o_1", MachineID: "m_1", SessionID: "s_1"},
		"a session without a computer": {Role: accessdomain.RoleSession, Owner: "o_1", SessionID: "s_1"},
	}
	right := map[spec.Auth]string{spec.AuthKeyHelper: "nobody", spec.AuthOwner: "the owner", spec.AuthSession: "a session"}
	try := func(e spec.Endpoint, p *accessdomain.Principal) error {
		return calls.Handle(httptest.NewRecorder(), httptest.NewRequest(e.Method, keyPath(e), strings.NewReader("{}")), e, p)
	}
	for _, e := range spec.KeyEndpoints {
		for who, p := range callers {
			if err := try(e, p); (who == right[e.Auth]) == kernel.Is(err, kernel.KindForbidden) {
				t.Errorf("%s by %s: %v", e.Name, who, err)
			}
		}
		if _, err := calls.Guard(httptest.NewRequest(e.Method, keyPath(e), strings.NewReader("{}")), e); err == nil {
			t.Errorf("the helper's guard let an unsigned %s in", e.Name)
		} else if e.Auth != spec.AuthKeyHelper && !kernel.Is(err, kernel.KindForbidden) {
			t.Errorf("the helper's guard on %s: %v", e.Name, err)
		}
	}
	if err := try(spec.Endpoint{Name: "key-new", Method: "GET", Path: "/", Auth: spec.AuthOwner}, owner); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("a call nobody wrote: %v", err)
	}
}

// Without a sign-in a caller may send only as much as a statement needs, and
// no call about keys takes more than a sealed key.
func TestKeyCallsTakeNoLargeBody(t *testing.T) {
	k := newKeyHarness(t)
	fill := func(n int) []byte { return []byte(`{"sig":"` + strings.Repeat("a", n-len(`{"sig":""}`)) + `"}`) }
	for _, e := range spec.KeyEndpoints {
		if e.Input == nil {
			continue
		}
		token := map[spec.Auth]string{spec.AuthOwner: k.person, spec.AuthSession: k.agent}[e.Auth]
		if code, got := k.raw(t, e.Method, keyPath(e), token, fill(32<<10+1)); code != http.StatusBadRequest || !bytes.Contains(got, []byte("too large")) {
			t.Errorf("%s with a byte too many: %d %s", e.Name, code, got)
		}
		if code, got := k.raw(t, e.Method, keyPath(e), token, fill(32<<10)); code == http.StatusOK || bytes.Contains(got, []byte("too large")) {
			t.Errorf("%s with 32 KB: %d %s", e.Name, code, got)
		}
	}
}

// oneKeyRequest knows one request, and nobody may change it.
type oneKeyRequest struct {
	keyuse.Store
	q *keydomain.Request
}

func (s oneKeyRequest) KeyRequestOfHelper(context.Context, string) (*keydomain.Request, error) {
	return s.q, nil
}

// Whatever comes without a sign-in is refused, unless the helper signed it.
func FuzzKeyStatementCall(f *testing.F) {
	helper := keytest.NewIdentity(7)
	c := keywire.Context{Server: "https://cadenza.test", Account: "o_1", Machine: "m_1"}
	clock := kernel.NewFakeClock(time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC))
	v, _ := keytest.Example(helper, c, clock.Now(), keytest.StoryNamed("refused"))
	stored := &keydomain.Request{ID: v["id"].(string), Owner: "o_1", MachineID: "m_1", HelperID: helper.ID(), Key: keywire.Base64(helper.Public()), State: keydomain.RequestSent}
	path := func(e spec.Endpoint) string { return strings.ReplaceAll(e.Path, "{id}", stored.ID) }
	for _, sig := range []string{"check_newer_sig", "request_sig"} {
		body, _ := json.Marshal(keywire.Post{Statement: v["check"].(string), Sig: v[sig].(string)})
		f.Add(body, false)
	}
	f.Add([]byte(`{"statement":"","sig":""}`), true)
	f.Add([]byte(`{"statement":"{\"v\":1,\"op\":\"check\"}","sig":"AA"}`), false)
	f.Add([]byte(`null`), true)
	f.Add([]byte(`{"statement":"{\"v\":2}"}`), false)
	f.Fuzz(func(t *testing.T, body []byte, end bool) {
		s := keyuse.NewService(keyuse.Deps{Store: oneKeyRequest{q: stored}, Clock: clock, Server: c.Server})
		calls := httpapi.NewKeyCalls(s)
		e, _ := spec.LookupKey("key-check")
		if end {
			e, _ = spec.LookupKey("key-end")
		}
		r := httptest.NewRequest("POST", path(e), bytes.NewReader(body))
		r.SetPathValue("id", stored.ID)
		if _, err := calls.Guard(r, e); err == nil || kernel.Is(err, kernel.KindInternal) {
			t.Errorf("let in or broke: %v", err)
		}
		if err := calls.Handle(httptest.NewRecorder(), r, e, nil); err == nil || kernel.Is(err, kernel.KindInternal) {
			t.Errorf("answered or broke: %v", err)
		}
	})
}
