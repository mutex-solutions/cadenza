package webapp

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	"keys-page.html":            {Data: []byte(keysPageBuilt)},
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
	site := site(pagesConfig, handlerFor(pagesBuild, pagesConfig.APIURL))
	compared := []string{"Content-Security-Policy", "Cross-Origin-Opener-Policy", "Cross-Origin-Resource-Policy", "X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options",
		"Strict-Transport-Security", "Cache-Control", "Access-Control-Allow-Origin"}
	for _, p := range []string{"/", "/a/abcd1234", "/config.js", "/sw.js", "/page-frame.html", "/viewer/viewer-chart.js", "/assets/app-1.js",
		"/healthz", "/.well-known/assetlinks.json", "/.well-known/apple-app-site-association",
		"/settings", "/settings/agent-keys", "/settings/agent-keys/kr_1", "/settings/agent-keysmith"} {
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
	site := site(pagesConfig, handlerFor(pagesBuild, pagesConfig.APIURL))
	lines, shown := 0, 0
	for _, line := range strings.Split(readOut(t, out, "_redirects"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) == 3 && f[2] == "200" { // a page of our own under another address
			if get(site, "GET", strings.TrimSuffix(f[0], "*")).Body.String() != readOut(t, out, strings.TrimPrefix(f[1], "/")+".html") {
				t.Errorf("%s: another page than the server's", line)
			}
			shown++
			continue
		}
		if len(f) != 3 || !strings.HasSuffix(f[0], "/*") || !strings.HasSuffix(f[1], "/:splat") {
			t.Fatalf("bad redirect %q", line)
		}
		lines++
		p := strings.TrimSuffix(f[0], "*") + "x/y"
		r := get(site, "GET", p)
		if strconv.Itoa(r.Code) != f[2] || r.Header().Get("Location") != strings.TrimSuffix(f[1], ":splat")+"x/y" {
			t.Errorf("%s: Pages %s %s, server %d %s", p, f[2], f[1], r.Code, r.Header().Get("Location"))
		}
	}
	if lines != len(serverPages) || shown != 2 {
		t.Fatalf("%d redirects for %d server pages, %d addresses of keys", lines, len(serverPages), shown)
	}
}

func TestPagesHealthMatchesTheSite(t *testing.T) {
	out := writePages(t, pagesConfig)
	if readOut(t, out, "healthz") != get(site(pagesConfig, handler(pagesBuild)), "GET", "/healthz").Body.String() {
		t.Fatal("healthz differs from the server's")
	}
}

// hasFile looks for the exact name, as the host has it: a Mac's own disk takes
// any case.
func hasFile(out, name string) bool {
	dir, base := filepath.Split(filepath.Join(out, filepath.FromSlash(name)))
	files, err := os.ReadDir(dir)
	return err == nil && slices.ContainsFunc(files, func(f os.DirEntry) bool { return f.Name() == base && !f.IsDir() })
}

// pagesFile is the file Pages answers p with, "" for a redirect: it looks for
// the decoded address, then with .html, and falls back to index.html.
func pagesFile(t *testing.T, out, p string) string {
	t.Helper()
	for line := range strings.Lines(readOut(t, out, "_redirects")) {
		f := strings.Fields(line)
		if len(f) == 3 && (f[0] == p || strings.HasSuffix(f[0], "*") && strings.HasPrefix(p, strings.TrimSuffix(f[0], "*"))) {
			if f[2] != "200" {
				return ""
			}
			p = f[1]
			break
		}
	}
	p, err := url.PathUnescape(p)
	if err != nil {
		t.Fatal(err)
	}
	there := func(name string) bool { return hasFile(out, name) }
	switch name := strings.TrimPrefix(p, "/"); {
	case strings.HasSuffix(name, "/") && there(strings.TrimSuffix(name, "/")+".html"), strings.HasSuffix(name, ".html") && there(name):
		return "" // to the address without the slash or the ending
	case name != "" && there(name):
		return name
	case there(name + ".html"):
		return name + ".html"
	}
	return "index.html"
}

// The page for keys is a file like others there, so it has names of its own
// besides its addresses. Under each its answer, also one that leads elsewhere,
// has the strict rules. The app itself shows no keys at any address but those
// (client/apps/web/src/app/keysPage.test.ts).
func TestPagesSendsThePageForKeysOnlyWithItsRules(t *testing.T) {
	c := pagesConfig
	c.Turnstile, c.WebSources = true, true
	out := writePages(t, c)
	rules := parseHeaders(t, readOut(t, out, "_headers"))
	want := pagesResponse(rules, "/settings/agent-keys")
	if !strings.Contains(want.Get("Content-Security-Policy"), "trusted-types 'none'") {
		t.Fatalf("no strict policy: %q", want)
	}
	shown := 0
	for _, p := range []string{"/keys-page", "/keys-page.html", "/keys-page/", "/keys-page.html/", "/keys-page/index", "/keys-page/index.html", "/settings/agent-keys",
		"/settings/agent-keys/", "/settings/agent-keys/index.html", "/settings/agent-keys/kr_1",
		"/Keys-Page", "/KEYS-PAGE.HTML", "/keys-page.HTML", "/index/keys-page", "/Settings/Agent-Keys", "/settings/agent%2Dkeys", "/settings/agent%2dkeys", "/settings/keys-page"} {
		file, got := pagesFile(t, out, p), pagesResponse(rules, p)
		if file == keysPageFile {
			shown++
		}
		if file != keysPageFile && !strings.HasPrefix(p, "/keys-page") {
			if file != "index.html" {
				t.Errorf("%s: expected the ordinary app, got %s", p, file)
			}
			if !reflect.DeepEqual(got, pagesResponse(rules, "/")) {
				t.Errorf("%s: not the app headers", p)
			}
			continue
		}
		for name := range want {
			if got.Get(name) != want.Get(name) {
				t.Errorf("%s %s: %q, want %q", p, name, got.Get(name), want.Get(name))
			}
		}
	}
	if shown != 5 { // by its name, and four addresses
		t.Errorf("the page is shown at %d of these addresses", shown)
	}
}
