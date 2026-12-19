package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The policy follows the mode at each request: Turnstile appears when the
// server becomes public and goes when it turns Local again.
func TestPolicyFollowsTheMode(t *testing.T) {
	c, err := LoadConfig(env(smtpEnv(t, map[string]string{"CADENZA_TURNSTILE_SITE_KEY": "site", "CADENZA_TURNSTILE_SECRET": "secret"})))
	if err != nil {
		t.Fatal(err)
	}
	public := false
	h := (&Server{cfg: c}).secure(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), func() bool { return public })
	policy := func() string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		return rec.Header().Get("Content-Security-Policy")
	}
	for _, step := range []bool{false, true, false} {
		public = step
		if got := strings.Contains(policy(), "challenges.cloudflare.com"); got != step {
			t.Fatalf("public %v: Turnstile in the policy = %v", step, got)
		}
	}
}
