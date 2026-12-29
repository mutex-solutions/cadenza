package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Each of these stores a sign-in step for a while, so an account gets some a
// minute, far more than anybody signing in needs.
func TestStartingSignInStepsIsRateLimited(t *testing.T) {
	for _, path := range []string{"/api/v1/auth/app/code", "/api/v1/auth/passkeys/start"} {
		t.Run(path, func(t *testing.T) {
			h := newHarness(t)
			_, owner := h.Owner(t)
			for i := range 30 {
				if code, _ := h.call(t, "POST", path, owner, map[string]string{}, nil); code == http.StatusTooManyRequests {
					t.Fatalf("limited after %d", i)
				}
			}
			code, e := h.call(t, "POST", path, owner, map[string]string{}, nil)
			if code != http.StatusTooManyRequests || e.Kind != "rate_limited" || e.RetryAfter == 0 {
				t.Fatalf("call 31: %d %+v", code, e)
			}
		})
	}
}

// Each of these waits for a server the account chose.
func TestAskingASourceIsRateLimited(t *testing.T) {
	for _, what := range []string{"can", "handle"} {
		t.Run(what, func(t *testing.T) {
			h := newHarness(t)
			_, owner := h.Owner(t)
			ask := func() int {
				code, _ := h.call(t, "GET", "/api/v1/share-hosts/sh_none/"+what, owner, nil, nil)
				return code
			}
			for i := range 60 {
				if code := ask(); code != http.StatusNotFound {
					t.Fatalf("call %d: %d", i+1, code)
				}
			}
			if code := ask(); code != http.StatusTooManyRequests {
				t.Fatalf("call 61: %d", code)
			}
		})
	}
}

// Checking, previewing, saving and reading templates have a limit for each account,
// far above what the apps and agents ask for. Another account keeps its own.
func TestTemplatesAreReadAndCheckedOnlySoOften(t *testing.T) {
	for _, c := range []struct {
		method, path string
		limit        int
	}{
		{"POST", "/api/v1/catalog/check", 240},
		{"POST", "/api/v1/pages/preview", 240},
		{"POST", "/api/v1/blocks/card/fill", 240},
		{"POST", "/api/v1/catalog", 240},
		{"POST", "/api/v1/templates", 240},
		{"GET", "/api/v1/templates/note", 1200},
		{"GET", "/api/v1/catalog/template/note", 1200},
	} {
		t.Run(c.path, func(t *testing.T) {
			h := newHarness(t)
			h.Public(t)
			_, owner := h.Owner(t)
			_, other := h.Member(t, "mate@example.com", account.RoleMember)
			var body any
			if c.method == "POST" {
				body = map[string]string{}
			}
			for i := range c.limit {
				if code, _ := h.call(t, c.method, c.path, owner, body, nil); code == http.StatusTooManyRequests {
					t.Fatalf("limited after %d", i)
				}
			}
			if code, e := h.call(t, c.method, c.path, owner, body, nil); code != http.StatusTooManyRequests || e.RetryAfter == 0 {
				t.Errorf("call %d: %d %+v", c.limit+1, code, e)
			}
			if code, _ := h.call(t, c.method, c.path, other, body, nil); code == http.StatusTooManyRequests {
				t.Error("another account was limited")
			}
		})
	}
}
