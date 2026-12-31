package webapp

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mutex-solutions/cadenza/internal/domain/linksdomain"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadSiteConfig(t *testing.T) {
	c, err := LoadSiteConfig(env(map[string]string{
		"CADENZA_API_URL":             " https://api.example.com/ ",
		"CADENZA_FILES_URL":           "https://r2.example.com, https://*.cdn.example.com",
		"CADENZA_ANDROID_APP_ID":      "solutions.mutex.cadenza",
		"CADENZA_ANDROID_CERT_SHA256": "AA:BB,CC:DD",
		"CADENZA_APPLE_APP_ID":        "TEAM.solutions.mutex.cadenza",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8080" || c.APIURL != "https://api.example.com" {
		t.Fatalf("addr %q api %q", c.Addr, c.APIURL)
	}
	if strings.Join(c.FilesURLs, " ") != "https://r2.example.com https://*.cdn.example.com" {
		t.Fatalf("files %q", c.FilesURLs)
	}
	if c.Apps.AndroidPackage != "solutions.mutex.cadenza" || len(c.Apps.AndroidCerts) != 2 || c.Apps.AppleAppID != "TEAM.solutions.mutex.cadenza" {
		t.Fatalf("apps %+v", c.Apps)
	}
	if c, err := LoadSiteConfig(env(map[string]string{"CADENZA_API_URL": "http://localhost:9000", "CADENZA_ADDR": ":9090"})); err != nil ||
		c.APIURL != "http://localhost:9000" || c.Addr != ":9090" {
		t.Fatalf("local http API: %+v %v", c, err)
	}
}

func TestLoadSiteConfigRefusesBadAddresses(t *testing.T) {
	for _, v := range []map[string]string{
		{},
		{"CADENZA_API_URL": "http://api.example.com"},
		{"CADENZA_API_URL": "https://api.example.com/v1"},
		{"CADENZA_API_URL": "https://api.example.com?x=1"},
		{"CADENZA_API_URL": "api.example.com"},
		{"CADENZA_API_URL": `https://a.example.com";alert(1);//`},
		{"CADENZA_API_URL": "https://api.example.com", "CADENZA_FILES_URL": "ftp://files.example.com"},
		{"CADENZA_API_URL": "https://api.example.com", "CADENZA_FILES_URL": "https://files.example.com; script-src *"},
		{"CADENZA_API_URL": "https://*.example.com"},
	} {
		if _, err := LoadSiteConfig(env(v)); err == nil {
			t.Errorf("%v: accepted", v)
		}
	}
}

func TestSiteServesTheAppWithItsConfig(t *testing.T) {
	h := site(SiteConfig{APIURL: "https://api.example.com", FilesURLs: []string{"https://r2.example.com"},
		Apps: linksdomain.Apps{AndroidPackage: "solutions.mutex.cadenza", AndroidCerts: []string{"AA:BB"}}},
		handler(fstest.MapFS{
			"index.html":      {Data: []byte(`<html>app</html>`)},
			"assets/app-1.js": {Data: []byte("js")},
			"config.js":       {Data: []byte(`window.cadenzaConfig = { apiUrl: "" };`)},
		}))

	r := get(h, "GET", "/config.js")
	if r.Code != 200 || r.Body.String() != "window.cadenzaConfig = {\"apiUrl\":\"https://api.example.com\"};\n" ||
		r.Header().Get("Cache-Control") != "no-cache" || !strings.HasPrefix(r.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("config.js: %d %q %v", r.Code, r.Body, r.Header())
	}
	for _, p := range []string{"/", "/a/abcd1234", "/settings/account"} {
		if r := get(h, "GET", p); r.Code != 200 || r.Body.String() != "<html>app</html>" || r.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d %q %q", p, r.Code, r.Body, r.Header().Get("Cache-Control"))
		}
	}
	if r := get(h, "GET", "/assets/app-1.js"); r.Code != 200 || !strings.Contains(r.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("hashed asset: %d %q", r.Code, r.Header().Get("Cache-Control"))
	}
	if r := get(h, "GET", "/assets/gone.js"); r.Code != 404 {
		t.Errorf("missing asset: %d", r.Code)
	}
	if r := get(h, "GET", "/healthz"); r.Code != 200 || r.Body.String() != "ok\n" {
		t.Errorf("healthz: %d %q", r.Code, r.Body)
	}
	if r := get(h, "POST", "/"); r.Code != 405 {
		t.Errorf("POST: %d", r.Code)
	}
}

func TestSiteSendsSecurityHeaders(t *testing.T) {
	h := site(SiteConfig{APIURL: "https://api.example.com", FilesURLs: []string{"https://r2.example.com"}},
		handler(fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}}))
	for _, p := range []string{"/", "/config.js", "/p/x", "/healthz", "/nope.png"} {
		r := get(h, "GET", p)
		csp := r.Header().Get("Content-Security-Policy")
		if csp != ContentSecurityPolicy([]string{"https://api.example.com", "https://r2.example.com"}, nil, false) ||
			!strings.Contains(csp, "connect-src 'self' https://api.example.com https://r2.example.com;") ||
			!strings.Contains(csp, "frame-ancestors 'none'") ||
			!strings.Contains(csp, "script-src 'self' "+PageLinksHash+";") || strings.Contains(csp, "eval") {
			t.Errorf("%s: csp %q", p, csp)
		}
		if r.Header().Get("X-Content-Type-Options") != "nosniff" || r.Header().Get("X-Frame-Options") != "DENY" ||
			r.Header().Get("Referrer-Policy") != "no-referrer" || r.Header().Get("Strict-Transport-Security") == "" {
			t.Errorf("%s: headers %v", p, r.Header())
		}
	}
}

func TestSiteSendsServerPagesToTheAPI(t *testing.T) {
	h := site(SiteConfig{APIURL: "https://api.example.com"}, handler(fstest.MapFS{"index.html": {Data: []byte("app")}}))
	for _, p := range []string{"/p/team-retro", "/s/onboarding?x=1", "/invites/abc", "/invite/abc", "/l/abc", "/notice/abc"} {
		r := get(h, "GET", p)
		if r.Code != 302 || r.Header().Get("Location") != "https://api.example.com"+p {
			t.Errorf("%s: %d %q", p, r.Code, r.Header().Get("Location"))
		}
	}
	if r := get(h, "GET", "/people"); r.Code != 200 {
		t.Errorf("/people is the app's: %d", r.Code)
	}
}

func TestSiteServesWellKnownFiles(t *testing.T) {
	app := handler(fstest.MapFS{"index.html": {Data: []byte("app")}})
	h := site(SiteConfig{APIURL: "https://api.example.com",
		Apps: linksdomain.Apps{AndroidPackage: "solutions.mutex.cadenza", AndroidCerts: []string{"AA:BB"}}}, app)
	r := get(h, "GET", "/.well-known/assetlinks.json")
	if r.Code != 200 || !strings.Contains(r.Body.String(), "solutions.mutex.cadenza") || r.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("assetlinks: %d %q", r.Code, r.Body)
	}
	if r := get(h, "GET", "/.well-known/apple-app-site-association"); r.Code != 404 {
		t.Fatalf("no iOS app configured: %d", r.Code)
	}
}

// With CADENZA_WEB_SOURCES=on the split web app reaches the same servers the API's web app does.
func TestSiteAllowsWebSources(t *testing.T) {
	c, err := LoadSiteConfig(env(map[string]string{"CADENZA_API_URL": "https://api.example.com", "CADENZA_WEB_SOURCES": "on"}))
	if err != nil || !c.WebSources {
		t.Fatalf("%+v %v", c, err)
	}
	csp := c.policy(nil)
	if !strings.Contains(csp, "connect-src 'self' https://api.example.com https: http://localhost:* http://127.0.0.1:*;") ||
		!strings.Contains(csp, "img-src 'self' data: blob: https://api.example.com;") {
		t.Fatalf("csp %q", csp)
	}
	app := handler(fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}})
	page := func(c SiteConfig, h ...string) *httptest.ResponseRecorder {
		return request(site(c, app), "GET", "/", h...)
	}
	added := "cadenza_sources=https://other.example+https://files.example"
	if csp := page(c, "Cookie", added).Header().Get("Content-Security-Policy"); !strings.Contains(csp,
		"img-src 'self' data: blob: https://api.example.com https://other.example https://files.example;") {
		t.Fatalf("csp with an added server %q", csp)
	}
	off, _ := LoadSiteConfig(env(map[string]string{"CADENZA_API_URL": "https://api.example.com"}))
	if csp := page(off, "Cookie", added).Header().Get("Content-Security-Policy"); strings.Contains(csp, "https:;") || strings.Contains(csp, "other.example") {
		t.Fatalf("web sources off still allows other servers: %q", csp)
	}
	tag := page(c).Header().Get("ETag")
	if r := page(c, "If-None-Match", tag); r.Code != 304 {
		t.Fatalf("the same page: %d", r.Code)
	}
	if r := page(c, "If-None-Match", tag, "Cookie", added); r.Code != 200 {
		t.Fatalf("the page with another policy: %d", r.Code)
	}
}
