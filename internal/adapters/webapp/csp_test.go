package webapp

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

func TestPageLinksHash(t *testing.T) {
	source, err := os.ReadFile("../../../client/packages/viewer/src/sandbox.ts")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(source), "const LINK_SCRIPT = `")
	script, _, end := strings.Cut(rest, "`;")
	if !ok || !end {
		t.Fatal("missing viewer link script")
	}
	sum := sha256.Sum256([]byte(strings.ReplaceAll(script, "\r\n", "\n")))
	want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	if PageLinksHash != want {
		t.Fatalf("viewer link script changed: want %s", want)
	}
}

// Turnstile's origin is allowed for scripts and frames only when the server
// uses it, and the cadenza-web image and the Pages headers follow its site
// key setting.
func TestPolicyAllowsTurnstileOnlyWhenOn(t *testing.T) {
	off := ContentSecurityPolicy([]string{"https://api.example.com"}, false)
	on := ContentSecurityPolicy([]string{"https://api.example.com"}, true)
	if strings.Contains(off, TurnstileOrigin) {
		t.Fatalf("off: %s", off)
	}
	for _, want := range []string{"script-src 'self' " + TurnstileOrigin, "frame-src 'self' blob: data: " + TurnstileOrigin} {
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
