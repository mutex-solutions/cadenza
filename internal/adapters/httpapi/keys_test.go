package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// keyPath is a call's path with ids shaped like real ones.
func keyPath(e spec.Endpoint) string {
	return strings.NewReplacer("{machine}", "m_abcdefghijklmnopqrstuvwx45", "{id}", "kr_abcdefghijklmnopqrstuvwxyz").Replace(e.Path)
}

// keySpy counts who gets as far as the guard and the handler.
type keySpy struct{ guarded, handled []string }

func (s *keySpy) calls() httpapi.KeyCalls {
	return httpapi.KeyCalls{
		Guard: func(_ *http.Request, e spec.Endpoint) (*accessdomain.Principal, error) {
			s.guarded = append(s.guarded, e.Name)
			return nil, nil
		},
		Handle: func(w http.ResponseWriter, _ *http.Request, e spec.Endpoint, _ *accessdomain.Principal) error {
			s.handled = append(s.handled, e.Name)
			w.WriteHeader(http.StatusTeapot)
			return nil
		},
	}
}

func rawCall(t *testing.T, h http.Handler, method, path, token string) (int, http.Header, string) {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	h.ServeHTTP(w, r)
	body, err := io.ReadAll(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	return w.Code, w.Result().Header, string(body)
}

// keyCallers are the credentials the calls about keys take, by who may make
// them; the helper's own calls have none.
func keyCallers(t *testing.T, h *harness) map[spec.Auth]string {
	t.Helper()
	_, person := h.Owner(t)
	machine := h.Machine(t, "studio")
	agent, _ := h.Session(t, machine, "asker")
	return map[spec.Auth]string{spec.AuthMachine: machine, spec.AuthOwner: person, spec.AuthSession: agent}
}

func namedFeatures(t *testing.T, h *harness) []string {
	t.Helper()
	var v spec.Version
	h.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	return v.Features
}

// Only a server the calls were mounted on has them and names the feature;
// another one in the same process stays without.
func TestKeyCallsAreOnlyWhereTheyWereMounted(t *testing.T) {
	spy := &keySpy{}
	on, off := newHarness(t), newHarness(t)
	on.API.MountKeys(spy.calls())
	callers := keyCallers(t, on)
	if len(spec.KeyEndpoints) != 20 {
		t.Errorf("%d calls, want 20", len(spec.KeyEndpoints))
	}
	for _, e := range spec.KeyEndpoints {
		path := keyPath(e)
		if code, _, body := rawCall(t, off.API, e.Method, path, ""); code != http.StatusNotFound ||
			!strings.Contains(body, "no such API call: "+e.Method+" "+path) {
			t.Errorf("without the calls, %s %s: %d %s", e.Method, path, code, body)
		}
		if len(spy.handled) > 0 && spy.handled[len(spy.handled)-1] == e.Name {
			t.Errorf("%s reached the other server's handler", e.Name)
		}
		if code, _, body := rawCall(t, on.API, e.Method, path, callers[e.Auth]); code != http.StatusTeapot || spy.handled[len(spy.handled)-1] != e.Name {
			t.Errorf("with the calls, %s %s: %d %s", e.Method, path, code, body)
		}
	}
	if !slices.Equal(spy.guarded, []string{"key-check", "key-start", "key-report", "key-end"}) {
		t.Errorf("the helper's check was asked about %v", spy.guarded)
	}
	for range 2 {
		got := namedFeatures(t, on)
		if n := len(got) - len(spec.ServerFeatures()); n != 1 || got[len(got)-1] != spec.FeatureAgentKeys {
			t.Errorf("features with the calls: %v", got)
		}
	}
	if got := namedFeatures(t, off); !slices.Equal(got, spec.ServerFeatures()) || slices.Contains(got, spec.FeatureAgentKeys) {
		t.Errorf("features without the calls: %v", got)
	}
}

// Calls mounted without what answers them refuse everybody: nobody and the
// wrong kind of caller as everywhere else, the right one because the server
// can't do it yet. No one counts as a helper.
func TestKeyCallsWithoutTheirPartsRefuseEverybody(t *testing.T) {
	h, spy := newHarness(t), &keySpy{}
	h.API.MountKeys(httpapi.KeyCalls{Handle: spy.calls().Handle})
	without := newHarness(t)
	without.API.MountKeys(httpapi.KeyCalls{})
	callers, others := keyCallers(t, h), keyCallers(t, without)
	for _, e := range spec.KeyEndpoints {
		for auth, token := range map[spec.Auth]string{"": "", spec.AuthOwner: callers[spec.AuthOwner], spec.AuthSession: callers[spec.AuthSession]} {
			want := http.StatusForbidden
			switch {
			case e.Auth == spec.AuthKeyHelper:
				want = http.StatusServiceUnavailable
			case auth == "":
				want = http.StatusUnauthorized
			case auth == e.Auth:
				continue // reaches the handler
			}
			if code, _, body := rawCall(t, h.API, e.Method, keyPath(e), token); code != want {
				t.Errorf("%s by %q: %d %s, want %d", e.Name, auth, code, body, want)
			}
		}
		if code, _, body := rawCall(t, without.API, e.Method, keyPath(e), others[e.Auth]); code != http.StatusServiceUnavailable {
			t.Errorf("%s with nothing to answer it: %d %s", e.Name, code, body)
		}
	}
	if len(spy.handled) != 0 {
		t.Errorf("handled %v", spy.handled)
	}
}

// A body that isn't JSON, and too many calls without a sign-in from one
// address, are refused before anything about keys looks at them.
func TestKeyCallsHaveTheUsualLimits(t *testing.T) {
	h, spy := newHarness(t), &keySpy{}
	h.API.MountKeys(spy.calls())
	callers := keyCallers(t, h)
	for _, e := range spec.KeyEndpoints {
		if e.Input == nil {
			continue
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(e.Method, keyPath(e), strings.NewReader("{}"))
		r.Header.Set("Content-Type", "text/plain")
		r.Header.Set("Authorization", "Bearer "+callers[e.Auth])
		if h.API.ServeHTTP(w, r); w.Code != http.StatusBadRequest {
			t.Errorf("%s with text: %d %s", e.Name, w.Code, w.Body)
		}
	}
	if len(spy.guarded)+len(spy.handled) != 0 {
		t.Errorf("asked %v, handled %v", spy.guarded, spy.handled)
	}
	end, _ := spec.LookupKey("key-end")
	for range 600 {
		if code, _, body := rawCall(t, h.API, end.Method, keyPath(end), ""); code != http.StatusTeapot {
			t.Fatalf("a helper's report: %d %s", code, body)
		}
	}
	if code, _, body := rawCall(t, h.API, end.Method, keyPath(end), ""); code != http.StatusTooManyRequests || len(spy.guarded) != 600 {
		t.Errorf("one more this minute: %d %s, checked %d", code, body, len(spy.guarded))
	}
	check, _ := spec.LookupKey("key-check")
	for range 700 { // asked every second while a key is in use, so it may come more often
		if code, _, body := rawCall(t, h.API, check.Method, keyPath(check), ""); code != http.StatusTeapot {
			t.Fatalf("a helper's check: %d %s", code, body)
		}
	}
}

func TestKeyBodyLimitAtTheSignedGuard(t *testing.T) {
	h := newHarness(t)
	var read int
	calls := (&keySpy{}).calls()
	calls.Guard = func(r *http.Request, _ spec.Endpoint) (*accessdomain.Principal, error) {
		b, err := io.ReadAll(r.Body)
		read = len(b)
		return nil, err
	}
	h.API.MountKeys(calls)
	e, _ := spec.LookupKey("key-start")
	for _, n := range []int{64 << 10, (64 << 10) + 1} {
		r := httptest.NewRequest(e.Method, keyPath(e), strings.NewReader(strings.Repeat("a", n)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		read = 0
		h.API.ServeHTTP(w, r)
		if read != 64<<10 || (w.Code == http.StatusTeapot) != (n == 64<<10) {
			t.Errorf("%d bytes: read %d, status %d", n, read, w.Code)
		}
	}
}

// The full envelope passes the owner route only on a server offering keys.
func TestKeyAnswerBodyReachesOnlyTheMountedHandler(t *testing.T) {
	e, _ := spec.LookupKey("key-answer")
	answer := spec.Answer{Duration: 900, Sealed: keywire.Base64(make([]byte, keywire.SealedSize))}
	body, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	on, off := newHarness(t), newHarness(t)
	var got spec.Answer
	calls := (&keySpy{}).calls()
	calls.Handle = func(w http.ResponseWriter, r *http.Request, _ spec.Endpoint, _ *accessdomain.Principal) error {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	on.API.MountKeys(calls)
	for h, want := range map[*harness]int{on: http.StatusNoContent, off: http.StatusNotFound} {
		_, person := h.Owner(t)
		r := httptest.NewRequest(e.Method, keyPath(e), bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+person)
		w := httptest.NewRecorder()
		h.API.ServeHTTP(w, r)
		if w.Code != want || bytes.Contains(w.Body.Bytes(), []byte(answer.Sealed)) {
			t.Errorf("answer: status %d, want %d or response repeated ciphertext", w.Code, want)
		}
	}
	if got != answer {
		t.Fatal("answer changed or truncated")
	}
}
