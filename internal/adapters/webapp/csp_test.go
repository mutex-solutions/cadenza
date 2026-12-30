package webapp

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"testing/fstest"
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
	off := ContentSecurityPolicy([]string{"https://api.example.com"}, nil, false)
	on := ContentSecurityPolicy([]string{"https://api.example.com"}, nil, true)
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
	if h := string(pagesHeaders(c, nil)); !strings.Contains(h, TurnstileOrigin) {
		t.Fatalf("Pages headers without Turnstile: %s", h)
	}
}

// The frame page's header and the policy the viewer writes into the page say the same.
func TestWebPagePolicyMatchesTheViewer(t *testing.T) {
	source, err := os.ReadFile("../../../client/packages/viewer/src/sandbox.ts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), `"`+WebPagePolicy+`"`) {
		t.Fatalf("the viewer's web page policy is not %s", WebPagePolicy)
	}
	if _, err := os.Stat("../../../client/apps/web/public/" + pageFrame); err != nil {
		t.Fatalf("the web app has no frame page: %v", err)
	}
}

// An artifact's web page runs its inline scripts in the frame page only: the
// app keeps a policy with no inline scripts and is never framed.
func TestPageFrameHasItsOwnPolicy(t *testing.T) {
	build := fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}, pageFrame: {Data: []byte("frame")}}
	h := site(SiteConfig{APIURL: "https://api.example.com"}, handler(build))
	frame := get(h, "GET", "/"+pageFrame)
	if frame.Code != 200 || frame.Body.String() != "frame" {
		t.Fatalf("frame page: %d %q", frame.Code, frame.Body)
	}
	policy := frame.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "script-src 'unsafe-inline'", "sandbox allow-scripts", "frame-ancestors 'self'"} {
		if !strings.Contains(policy, want) {
			t.Errorf("frame policy %q lacks %q", policy, want)
		}
	}
	for _, never := range []string{"allow-same-origin", "connect-src", "http", "'self';"} {
		if strings.Contains(policy, never) {
			t.Errorf("frame policy %q has %q", policy, never)
		}
	}
	if got := frame.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("frame X-Frame-Options %q", got)
	}
	app := get(h, "GET", "/a/abcd1234").Header()
	script, _, _ := strings.Cut(strings.SplitN(app.Get("Content-Security-Policy"), "script-src", 2)[1], ";")
	if strings.Contains(script, "unsafe-inline") || app.Get("X-Frame-Options") != "DENY" ||
		!strings.Contains(app.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("app headers: %v", app)
	}
}
