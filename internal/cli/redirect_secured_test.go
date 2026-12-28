package cli

import (
	"net/http"
	"testing"
)

// A proxy that sends plain HTTP on to HTTPS under the same name keeps
// working, as does a redirect that only writes the usual port out.
func TestRedirectFollowsTheSameNameToHTTPS(t *testing.T) {
	check := newHTTPClient().CheckRedirect
	hop := func(method, target string) *http.Request {
		req, err := http.NewRequestWithContext(t.Context(), method, target, nil)
		must(t, err)
		return req
	}
	plain, secure := hop(http.MethodPost, "http://nas.example/api"), hop(http.MethodPost, "https://nas.example/api")
	for _, tc := range []struct {
		to   string
		via  []*http.Request
		want bool
	}{
		{"https://nas.example/api", []*http.Request{plain}, true},
		{"https://NAS.example:443/api", []*http.Request{plain, secure}, true},
		{"https://nas.example:443/api", []*http.Request{secure}, true},
		{"http://nas.example/api", []*http.Request{plain, secure}, false},
		{"https://nas.example:8443/api", []*http.Request{plain}, false},
		{"https://other.example/api", []*http.Request{plain}, false},
		{"https://user@nas.example/api", []*http.Request{plain}, false},
		{"https://nas.example/api", []*http.Request{hop(http.MethodPost, "http://nas.example:24817/api")}, false},
	} {
		if err := check(hop(http.MethodPost, tc.to), tc.via); (err == nil) != tc.want {
			t.Errorf("redirect to %s after %d hops: %v, want followed %v", tc.to, len(tc.via), err, tc.want)
		}
	}
}
