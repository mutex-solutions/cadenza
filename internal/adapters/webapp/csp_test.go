package webapp

import (
	"strings"
	"testing"
)

// Turnstile's origin is allowed for scripts and frames only when the server
// uses it, and the cadenza-web image and the Pages headers follow its site
// key setting.
func TestPolicyAllowsTurnstileOnlyWhenOn(t *testing.T) {
	off := ContentSecurityPolicy([]string{"https://api.example.com"}, false)
	on := ContentSecurityPolicy([]string{"https://api.example.com"}, true)
	if strings.Contains(off, TurnstileOrigin) {
		t.Fatalf("off: %s", off)
	}
	for _, want := range []string{"script-src 'self' 'unsafe-eval' 'wasm-unsafe-eval' " + TurnstileOrigin, "frame-src 'self' blob: data: " + TurnstileOrigin} {
		if !strings.Contains(on, want) {
			t.Fatalf("on: %s lacks %q", on, want)
		}
	}
	c, err := LoadSiteConfig(func(k string) string {
		return map[string]string{"CADENZA_API_URL": "https://api.example.com", "CADENZA_TURNSTILE_SITE_KEY": "site"}[k]
	})
	if err != nil || !c.Turnstile {
		t.Fatalf("site config: %+v %v", c, err)
	}
	if h := string(pagesHeaders(c)); !strings.Contains(h, TurnstileOrigin) {
		t.Fatalf("Pages headers without Turnstile: %s", h)
	}
}
