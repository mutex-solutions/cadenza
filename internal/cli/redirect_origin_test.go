package cli

import (
	"net/http"
	"testing"
)

func TestRedirectKeepsOrigin(t *testing.T) {
	check := newHTTPClient().CheckRedirect
	start, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://api.example/path", nil)
	must(t, err)
	for _, target := range []string{"https://other.example/", "https://api.example:8443/", "https://user@api.example/"} {
		next, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
		must(t, err)
		if check(next, []*http.Request{start}) == nil {
			t.Errorf("accepted %s", target)
		}
	}
}
