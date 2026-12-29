package httpapi_test

import (
	"net/http"
	"testing"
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
