package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The calls about keys keep the guards the spec gives them, whatever answers
// them: a part that lets everybody in still can't open a person's call to an
// agent, an agent's call to a person, or any of them to nobody.
func TestMountedKeyCallsKeepTheSpecsGuards(t *testing.T) {
	h := newHarness(t)
	var handled []string
	h.API.MountKeys(httpapi.KeyCalls{
		Guard: func(*http.Request, spec.Endpoint) (*accessdomain.Principal, error) { return nil, nil },
		Handle: func(w http.ResponseWriter, _ *http.Request, e spec.Endpoint, _ *accessdomain.Principal) error {
			handled = append(handled, e.Name)
			_, err := w.Write([]byte("{}"))
			return err
		},
	})
	_, person := h.Owner(t)
	agent, _ := h.Session(t, h.Machine(t, "studio"), "asker")
	checked := 0
	for _, e := range spec.KeyEndpoints {
		// The helper's two calls are signed in their body: only their own part can check that.
		if e.Auth == spec.AuthKeyHelper {
			continue
		}
		checked++
		wrong := map[spec.Auth]string{spec.AuthOwner: agent, spec.AuthMachine: agent, spec.AuthSession: person}[e.Auth]
		before := len(handled)
		var body any
		if e.Input != nil {
			body = struct{}{} // no JSON at all is refused before anybody is asked who they are
		}
		if code, got := h.call(t, e.Method, keyPath(e), "", body, nil); code != http.StatusUnauthorized && code != http.StatusForbidden {
			t.Errorf("%s (%s, %s) without credentials: %d %s, want it refused", e.Name, e.Auth, e.Guard, code, got.Kind)
		}
		if code, got := h.call(t, e.Method, keyPath(e), wrong, body, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Errorf("%s (%s, %s) with the wrong kind of credential: %d %s, want it refused", e.Name, e.Auth, e.Guard, code, got.Kind)
		}
		if len(handled) != before {
			t.Errorf("%s was answered %d times for callers its guard refuses", e.Name, len(handled)-before)
		}
	}
	if checked != 16 {
		t.Errorf("checked %d calls, want the 16 that take a sign-in or a session key", checked)
	}
}
