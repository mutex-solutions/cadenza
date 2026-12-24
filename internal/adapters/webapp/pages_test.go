package webapp

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mutex-solutions/cadenza/internal/domain/linksdomain"
)

var pagesConfig = SiteConfig{APIURL: "https://api.example.com", FilesURLs: []string{"https://r2.example.com"},
	Apps: linksdomain.Apps{AndroidPackage: "solutions.mutex.cadenza", AndroidCerts: []string{"AA:BB"}, AppleAppID: "TEAM.solutions.mutex.cadenza"}}

var pagesBuild = fstest.MapFS{
	"index.html":                {Data: []byte("<html>app</html>")},
	"config.js":                 {Data: []byte(`window.cadenzaConfig = { apiUrl: "" };`)},
	"page-frame.html":           {Data: []byte("frame")},
	"sw.js":                     {Data: []byte("sw")},
	"sw.js.br":                  {Data: []byte("br")},
	"sw.js.gz":                  {Data: []byte("gz")},
	"assets/app-1.js":           {Data: []byte("js")},
	"viewer/viewer-chart.js":    {Data: []byte("chart")},
	"viewer/viewer-chart.js.gz": {Data: []byte("gz")},
}

func writePages(t *testing.T, c SiteConfig) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "pages")
	if err := WritePages(c, pagesBuild, out); err != nil {
		t.Fatal(err)
	}
	return out
}

func readOut(t *testing.T, out, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWritePagesCopiesTheBuildWithItsConfig(t *testing.T) {
	out := writePages(t, pagesConfig)
	if got := readOut(t, out, "config.js"); got != string(configJS("https://api.example.com")) {
		t.Fatalf("config.js: %q", got)
	}
	for _, name := range []string{"index.html", "sw.js", "assets/app-1.js", "viewer/viewer-chart.js", "healthz", "assets/404.html", ".well-known/404.html"} {
		readOut(t, out, name)
	}
	for _, name := range []string{"sw.js.br", "sw.js.gz", "viewer/viewer-chart.js.gz", "404.html"} {
		if _, err := os.Stat(filepath.Join(out, name)); err == nil {
			t.Errorf("%s must not be published", name)
		}
	}
	var assetLinks, apple any
	if json.Unmarshal([]byte(readOut(t, out, ".well-known/assetlinks.json")), &assetLinks) != nil ||
		json.Unmarshal([]byte(readOut(t, out, ".well-known/apple-app-site-association")), &apple) != nil {
		t.Fatal(".well-known files must be JSON")
	}
	if readOut(t, out, ".well-known/assetlinks.json") != string(pagesConfig.Apps.AssetLinks()) {
		t.Fatal("assetlinks.json differs from the server's")
	}
}

func TestWritePagesLeavesOutUnconfiguredApps(t *testing.T) {
	out := writePages(t, SiteConfig{APIURL: "https://api.example.com"})
	if _, err := os.Stat(filepath.Join(out, ".well-known", "assetlinks.json")); err == nil {
		t.Fatal("assetlinks.json without an Android app")
	}
	if strings.Contains(readOut(t, out, "_headers"), "assetlinks") {
		t.Fatal("_headers names a file that isn't there")
	}
}

func TestWritePagesRefusesBadInput(t *testing.T) {
	full := t.TempDir()
	if err := os.WriteFile(filepath.Join(full, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		from fstest.MapFS
		out  string
	}{
		"no index.html":    {fstest.MapFS{"sw.js": {}}, ""},
		"top-level 404":    {fstest.MapFS{"index.html": {}, "404.html": {}}, ""},
		"pruned build":     {fstest.MapFS{"index.html": {}, "app.js.gz": {}}, ""},
		"output not empty": {pagesBuild, full},
	} {
		out := c.out
		if out == "" {
			out = filepath.Join(t.TempDir(), "out")
		}
		if err := WritePages(pagesConfig, c.from, out); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// pagesRule is one block of a _headers file.
type pagesRule struct {
	pattern string
	detach  []string
	set     [][2]string
}

// parseHeaders reads a _headers file as Pages does, failing on anything it
// would not accept.
func parseHeaders(t *testing.T, text string) []pagesRule {
	t.Helper()
	var rules []pagesRule
	for i, line := range strings.Split(text, "\n") {
		if len(line) > 2000 {
			t.Fatalf("line %d is over Pages' 2,000 characters", i+1)
		}
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
		case !strings.HasPrefix(line, " "):
			if !strings.HasPrefix(line, "/") {
				t.Fatalf("line %d: bad pattern %q", i+1, line)
			}
			rules = append(rules, pagesRule{pattern: line})
		case len(rules) == 0:
			t.Fatalf("line %d: header outside a rule", i+1)
		case strings.HasPrefix(trimmed, "! "):
			rules[len(rules)-1].detach = append(rules[len(rules)-1].detach, strings.TrimPrefix(trimmed, "! "))
		default:
			name, value, ok := strings.Cut(trimmed, ": ")
			if !ok || name == "" || value == "" {
				t.Fatalf("line %d: bad header %q", i+1, line)
			}
			rules[len(rules)-1].set = append(rules[len(rules)-1].set, [2]string{name, value})
		}
	}
	if len(rules) > 100 {
		t.Fatalf("%d rules, over Pages' 100", len(rules))
	}
	return rules
}

// pagesResponse is what Pages sends for p with these rules: its defaults,
// then each matching rule in file order, detaches first, repeated headers
// joined.
func pagesResponse(rules []pagesRule, p string) http.Header {
	h := http.Header{"Access-Control-Allow-Origin": {"*"}, "Cache-Control": {"public, max-age=0, must-revalidate"}}
	for _, r := range rules {
		prefix, splat := strings.CutSuffix(r.pattern, "*")
		matches := p == r.pattern
		if splat {
			matches = strings.HasPrefix(p, prefix)
		}
		if !matches {
			continue
		}
		for _, name := range r.detach {
			h.Del(name)
		}
		for _, kv := range r.set {
			if old := h.Get(kv[0]); old != "" {
				h.Set(kv[0], old+", "+kv[1])
			} else {
				h.Set(kv[0], kv[1])
			}
		}
	}
	return h
}

// The point of WritePages: Pages answers with the headers Site sends.
func TestPagesHeadersMatchTheSite(t *testing.T) {
	out := writePages(t, pagesConfig)
	rules := parseHeaders(t, readOut(t, out, "_headers"))
	site := site(pagesConfig, handler(pagesBuild))
	compared := []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options",
		"Strict-Transport-Security", "Cache-Control", "Access-Control-Allow-Origin"}
	for _, p := range []string{"/", "/a/abcd1234", "/config.js", "/sw.js", "/page-frame.html", "/viewer/viewer-chart.js", "/assets/app-1.js",
		"/healthz", "/.well-known/assetlinks.json", "/.well-known/apple-app-site-association"} {
		want := get(site, "GET", p).Header()
		got := pagesResponse(rules, p)
		for _, name := range compared {
			if got.Get(name) != want.Get(name) {
				t.Errorf("%s %s: Pages %q, server %q", p, name, got.Get(name), want.Get(name))
			}
		}
		if strings.HasPrefix(p, "/.well-known/") || p == "/healthz" {
			if got.Get("Content-Type") != want.Get("Content-Type") {
				t.Errorf("%s Content-Type: Pages %q, server %q", p, got.Get("Content-Type"), want.Get("Content-Type"))
			}
		}
	}
}

func TestPagesRedirectsMatchTheSite(t *testing.T) {
	out := writePages(t, pagesConfig)
	site := site(pagesConfig, handler(pagesBuild))
	lines := 0
	for _, line := range strings.Split(readOut(t, out, "_redirects"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		f := strings.Fields(line)
		if len(f) != 3 || !strings.HasSuffix(f[0], "/*") || !strings.HasSuffix(f[1], "/:splat") {
			t.Fatalf("bad redirect %q", line)
		}
		p := strings.TrimSuffix(f[0], "*") + "x/y"
		r := get(site, "GET", p)
		if strconv.Itoa(r.Code) != f[2] || r.Header().Get("Location") != strings.TrimSuffix(f[1], ":splat")+"x/y" {
			t.Errorf("%s: Pages %s %s, server %d %s", p, f[2], f[1], r.Code, r.Header().Get("Location"))
		}
	}
	if lines != len(serverPages) {
		t.Fatalf("%d redirects for %d server pages", lines, len(serverPages))
	}
}

func TestPagesHealthMatchesTheSite(t *testing.T) {
	out := writePages(t, pagesConfig)
	if readOut(t, out, "healthz") != get(site(pagesConfig, handler(pagesBuild)), "GET", "/healthz").Body.String() {
		t.Fatal("healthz differs from the server's")
	}
}
