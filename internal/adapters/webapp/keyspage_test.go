package webapp

import (
	"compress/gzip"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

const keysPageBuilt = `<html><script type="importmap">{"integrity":{"/assets/app-1.js":"sha256-a"}}</script>` +
	`<script src="/config.js" integrity="sha256-built"></script>keys</html>`

func directive(policy, name string) string {
	for d := range strings.SplitSeq(policy, "; ") {
		if value, ok := strings.CutPrefix(d, name+" "); ok {
			return value
		}
	}
	return ""
}

func TestKeysHaveAPageAndAPolicyOfTheirOwn(t *testing.T) {
	list := hashOf([]byte(`{"integrity":{"/assets/app-1.js":"sha256-a"}}`))
	for name, c := range map[string]struct {
		h             http.Handler
		calls, config string
	}{
		"in the server": {handler(pagesBuild), "'self'", "sha256-built"},
		"apart from it": {site(SiteConfig{APIURL: "https://api.example.com", FilesURLs: []string{"https://r2.example.com"}, Turnstile: true, WebSources: true},
			handlerFor(pagesBuild, "https://api.example.com")), "'self' https://api.example.com", hashOf(configJS("https://api.example.com"))},
	} {
		t.Run(name, func(t *testing.T) {
			for _, p := range []string{"/settings/agent-keys", "/settings/agent-keys/", "/settings/agent-keys/kr_1", "/settings/agent%2Dkeys/kr_1"} {
				r := get(c.h, "GET", p)
				h := r.Header()
				if r.Code != 200 || !strings.Contains(r.Body.String(), "keys</html>") || !strings.Contains(r.Body.String(), `integrity="`+c.config+`"`) {
					t.Fatalf("%s: %d %q", p, r.Code, r.Body)
				}
				policy := h.Get("Content-Security-Policy")
				for name, want := range map[string]string{"default-src": "'none'", "script-src": "'self' '" + list + "'", "style-src": "'self'",
					"connect-src": c.calls, "frame-src": "'none'", "frame-ancestors": "'none'", "form-action": "'none'", "object-src": "'none'",
					"base-uri": "'none'", "worker-src": "'none'", "require-trusted-types-for": "'script'", "trusted-types": "'none'"} {
					if got := directive(policy, name); got != want {
						t.Errorf("%s %s: %q, want %q", p, name, got, want)
					}
				}
				for name, want := range map[string]string{"Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Resource-Policy": "same-origin",
					"Referrer-Policy": "no-referrer", "X-Frame-Options": "DENY",
					"Cache-Control": "no-store", "ETag": ""} {
					if got := h.Get(name); got != want {
						t.Errorf("%s %s: %q, want %q", p, name, got, want)
					}
				}
			}
			for _, p := range []string{"/", "/settings", "/settings/agent-keysmith", "/settings/notifications"} {
				if r := get(c.h, "GET", p); r.Body.String() != "<html>app</html>" || r.Header().Get("Cross-Origin-Opener-Policy") != "" {
					t.Errorf("%s: %q", p, r.Body)
				}
			}
			if r := get(c.h, "GET", "/keys-page.html"); r.Code != 404 {
				t.Errorf("the page without its policy: %d", r.Code)
			}
		})
	}
}

func TestTheKeysPageIsSentCompressedAndWithoutABody(t *testing.T) {
	h := handler(pagesBuild)
	req := httptest.NewRequest("GET", "/settings/agent-keys", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(zr); err != nil || string(b) != keysPageBuilt {
		t.Fatalf("%q, %v", b, err)
	}
	if r := get(h, "HEAD", "/settings/agent-keys"); r.Code != 200 || r.Body.Len() != 0 {
		t.Fatalf("HEAD: %d, %d bytes", r.Code, r.Body.Len())
	}
}

func TestAKeysPageWithoutHashesIsADamagedBuild(t *testing.T) {
	for _, page := range []string{"<html></html>", `<script type="importmap">{}</script>`} {
		files := maps.Clone(pagesBuild)
		files["keys-page.html"] = &fstest.MapFile{Data: []byte(page)}
		if r := get(handler(files), "GET", "/"); r.Code != 500 {
			t.Errorf("%q: %d", page, r.Code)
		}
	}
}

// The page that the web app's build made, when there is one.
func TestTheBuiltKeysPageNamesEveryFileWithItsHash(t *testing.T) {
	body, err := dist.ReadFile("dist/" + keysPageFile)
	if err != nil {
		t.Skip("the web app isn't built")
	}
	for _, tag := range regexp.MustCompile(`<script[^>]*>|<link rel="(?:modulepreload|stylesheet)"[^>]*>`).FindAllString(string(body), -1) {
		if tag != `<script type="importmap">` && !strings.Contains(tag, ` integrity="sha256-`) {
			t.Errorf("without a hash: %s", tag)
		}
	}
}
