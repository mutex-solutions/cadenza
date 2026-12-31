//go:build linux || darwin

package cli

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// A server that no longer knows the request, as after its account was deleted,
// ends what runs with the key. Nothing else that isn't an answer does.
func TestKeyInUseEndsWhenTheServerDoesNotKnowIt(t *testing.T) {
	const unknown = `{"error":{"kind":"forbidden","reason":"bad_signature","message":"this computer didn't sign this"}}`
	a, _, _, _ := newHelpApp(t)
	const server = "https://example.test"
	must(t, a.saveConfig(&Config{Server: server, MachineID: "computer"}, "machine-key"))
	c := w.Context{Server: server, Machine: "computer", Account: "account"}
	k, err := a.localIdentity(c, "machine-key")
	must(t, err)
	_, err = k.identity.Pair(c)
	must(t, err)
	for _, tc := range []struct {
		name   string
		status int
		body   string
		ends   bool
	}{
		{"unknown to the server", 403, unknown, true},
		{"stopped", 200, `{"id":"kr_local","state":"closed","result":"stopped"}`, true},
		{"in use", 200, `{"id":"kr_local","state":"live"}`, false},
		{"a proxy's page", 403, "<html>Forbidden</html>", false},
		{"a proxy's JSON", 403, `{"error":"bad_signature","reason":"bad_signature"}`, false},
		{"a proxy's empty answer", 403, "", false},
		{"another refusal", 403, `{"error":{"kind":"forbidden","message":"this account is suspended"}}`, false},
		{"the word in another refusal", 403, `{"error":{"kind":"forbidden","message":"bad_signature"}}`, false},
		{"another kind", 403, `{"error":{"kind":"conflict","reason":"bad_signature"}}`, false},
		{"not found", 404, unknown, false},
		{"stale", 409, `{"error":{"kind":"conflict","reason":"stale"}}`, false},
		{"too many", 429, "", false},
		{"a server error", 500, `{"error":{"kind":"internal","message":"internal error"}}`, false},
		{"a server error with the word", 500, unknown, false},
		{"a server that starts again", 503, unknown, false},
		{"a redirect", 302, unknown, false},
		{"no server", 0, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.HTTP = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
				if tc.status == 0 {
					return nil, errors.New("connection refused")
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"/other"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			h := &keeper{keyAgent: k, why: w.Lost, plan: w.Request{ID: "kr_local"}}
			if live, _ := h.live(t.Context()); live == tc.ends {
				t.Errorf("a key for a time stays in use: %t", live)
			}
			if stopped, _ := h.stopped(t.Context(), "kr_local"); (stopped != "") != tc.ends {
				t.Errorf("the program of a key given once is stopped: %q", stopped)
			}
		})
	}
}
