package app

import (
	"strings"
	"testing"
)

// Turnstile needs both keys or neither; with both, the web app's policy
// allows it.
func TestConfigTurnstile(t *testing.T) {
	for _, one := range []map[string]string{{"CADENZA_TURNSTILE_SITE_KEY": "site"}, {"CADENZA_TURNSTILE_SECRET": "secret"}} {
		if _, err := LoadConfig(env(smtpEnv(t, one))); err == nil || !strings.Contains(err.Error(), "CADENZA_TURNSTILE") {
			t.Fatalf("one key of %v: %v", one, err)
		}
	}
	c, err := LoadConfig(env(smtpEnv(t, map[string]string{"CADENZA_TURNSTILE_SITE_KEY": " site ", "CADENZA_TURNSTILE_SECRET": "secret"})))
	if err != nil || c.Accounts.TurnstileSiteKey != "site" || c.Accounts.TurnstileSecret != "secret" {
		t.Fatalf("both keys: %+v %v", c.Accounts, err)
	}
	s := &Server{cfg: c}
	if !strings.Contains(s.contentSecurityPolicy(true, nil), "https://challenges.cloudflare.com") {
		t.Fatal("the web app's policy doesn't allow Turnstile")
	}
	if strings.Contains(s.contentSecurityPolicy(false, nil), "challenges.cloudflare.com") {
		t.Fatal("Turnstile allowed in Local mode")
	}
	off, err := LoadConfig(env(smtpEnv(t, nil)))
	if err != nil || strings.Contains((&Server{cfg: off}).contentSecurityPolicy(true, nil), "challenges.cloudflare.com") {
		t.Fatalf("Turnstile allowed without its keys: %v", err)
	}
}
