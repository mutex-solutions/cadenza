package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A server without the calls about keys keeps nothing about them: a device
// that says it shows requests for keys is stored like any other. One with the
// calls keeps what the device said.
func TestADeviceSaysItShowsKeysOnlyWhereTheyAreOn(t *testing.T) {
	for name, on := range map[string]bool{"off": false, "on": true} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			if on {
				h.API.MountKeys(httpapi.KeyCalls{})
			}
			owner, person := h.Owner(t)
			var out spec.DeviceOutput
			h.mustCall(t, "POST", "/api/v1/devices", person,
				spec.DeviceInput{Provider: "webpush", Token: json.RawMessage(`{"endpoint":"https://push.test/a"}`), Name: "Pixel", Keys: true}, &out)
			d, err := h.Store.Notify().GetDevice(t.Context(), owner, out.DeviceID)
			if err != nil || d.Keys != on {
				t.Errorf("stored keys %v, %v, want %v", d.Keys, err, on)
			}
		})
	}
}

// Who is refused never reaches the handler, for any call: nobody by the
// ordinary check, a helper's call by the helper's own.
func TestARefusedKeyCallReachesNoHandler(t *testing.T) {
	h, spy := newHarness(t), &keySpy{}
	calls := spy.calls()
	calls.Guard = func(*http.Request, spec.Endpoint) (*accessdomain.Principal, error) {
		return nil, kernel.Forbidden("not you")
	}
	h.API.MountKeys(calls)
	for _, e := range spec.KeyEndpoints {
		code, header, body := rawCall(t, h.API, e.Method, keyPath(e), "")
		want, says := http.StatusUnauthorized, "no credentials"
		if e.Auth == spec.AuthKeyHelper {
			want, says = http.StatusForbidden, "not you"
		}
		if code != want || !strings.Contains(body, says) {
			t.Errorf("%s: %d %s", e.Name, code, body)
		}
		if header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s may be cached: %q", e.Name, header.Get("Cache-Control"))
		}
	}
	if len(spy.handled) != 0 {
		t.Errorf("handled %v", spy.handled)
	}
}

// A browser's change from another site is refused before anything about keys
// is asked, as for every other call a person makes.
func TestKeyCallsRefuseOtherSites(t *testing.T) {
	h, spy := newHarness(t), &keySpy{}
	h.API.MountKeys(spy.calls())
	ask := func(method, path string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://other.example")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		h.API.ServeHTTP(w, r)
		return w.Code
	}
	if code := ask("POST", "/api/v1/devices"); code != http.StatusForbidden {
		t.Fatalf("an ordinary call from another site: %d", code)
	}
	for _, e := range spec.KeyEndpoints {
		if e.Auth != spec.AuthOwner || e.Method == http.MethodGet {
			continue
		}
		if code := ask(e.Method, keyPath(e)); code != http.StatusForbidden {
			t.Errorf("%s from another site: %d", e.Name, code)
		}
	}
	if len(spy.handled) != 0 {
		t.Errorf("handled %v", spy.handled)
	}
}

// Who may make each call: a session for its own computer, the person who owns
// the account, or the helper of that one request. Nothing is open to all.
func TestWhoMayMakeEachKeyCall(t *testing.T) {
	type who struct {
		auth  spec.Auth
		guard spec.Guard
	}
	machine := who{spec.AuthMachine, spec.GuardMachineKey}
	agent, person, helper := who{spec.AuthSession, spec.GuardKeyMachine}, who{spec.AuthOwner, spec.GuardOwnerOnly}, who{spec.AuthKeyHelper, spec.GuardKeyHelper}
	want := map[string]who{
		"key-context": machine, "key-helper-pair": machine, "key-status": machine, "key-grants": agent, "key-helper-nomatch": person, "key-start": helper, "key-report": helper, "key-ask": agent,
		"key-helpers": person, "key-helper-approve": person, "key-helper-block": person, "key-helper-remove": person,
		"key-requests": person, "key-request": person, "key-answer": person, "key-refuse": person, "key-stop": person, "key-done": person,
		"key-check": helper, "key-end": helper,
	}
	for _, e := range spec.KeyEndpoints {
		if got := (who{e.Auth, e.Guard}); got != want[e.Name] {
			t.Errorf("%s is for %v, want %v", e.Name, got, want[e.Name])
		}
		delete(want, e.Name)
	}
	if len(want) != 0 {
		t.Errorf("missing: %v", want)
	}
}
