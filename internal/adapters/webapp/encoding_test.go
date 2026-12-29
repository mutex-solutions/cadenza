package webapp

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mutex-solutions/cadenza/internal/pkg/httpencoding"
)

// precompressedApp is a build with Brotli and gzip copies of one script, only
// a Brotli copy of the manifest, and no copies of a small file.
var precompressedApp = fstest.MapFS{
	"index.html":              {Data: []byte("<html>app</html>")},
	"assets/app-1.js":         {Data: []byte("raw js")},
	"assets/app-1.js.br":      {Data: []byte("br js")},
	"assets/app-1.js.gz":      {Data: []byte("gz js")},
	"manifest.webmanifest":    {Data: []byte("{}")},
	"manifest.webmanifest.br": {Data: []byte("br manifest")},
	"assets/tiny-2.js":        {Data: []byte("tiny")},
}

func getEncoded(method, path, acceptEncoding string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if acceptEncoding != "" {
		req.Header.Set("Accept-Encoding", acceptEncoding)
	}
	rec := httptest.NewRecorder()
	handler(precompressedApp).ServeHTTP(rec, req)
	return rec
}

func TestServesPrecompressedCopies(t *testing.T) {
	cases := []struct {
		name, path, accept       string
		body, encoding, mimeType string
		vary                     bool
	}{
		{"brotli preferred", "/assets/app-1.js", "gzip, deflate, br, zstd", "br js", "br", "text/javascript; charset=utf-8", true},
		{"gzip without brotli (plain HTTP)", "/assets/app-1.js", "gzip, deflate", "gz js", "gzip", "text/javascript; charset=utf-8", true},
		{"brotli refused with q=0", "/assets/app-1.js", "br;q=0, gzip", "gz js", "gzip", "text/javascript; charset=utf-8", true},
		{"nothing accepted", "/assets/app-1.js", "", "raw js", "", "text/javascript; charset=utf-8", true},
		{"identity only", "/assets/app-1.js", "identity", "raw js", "", "text/javascript; charset=utf-8", true},
		{"only a brotli copy, client wants gzip", "/manifest.webmanifest", "gzip", "{}", "", "", true},
		{"type of an extension mime doesn't know", "/manifest.webmanifest", "br", "br manifest", "br", "application/manifest+json", true},
		{"no copies: no Vary", "/assets/tiny-2.js", "br, gzip", "tiny", "", "text/javascript; charset=utf-8", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := getEncoded("GET", c.path, c.accept)
			if r.Code != 200 || r.Body.String() != c.body {
				t.Fatalf("got %d %q, want 200 %q", r.Code, r.Body, c.body)
			}
			if got := r.Header().Get("Content-Encoding"); got != c.encoding {
				t.Errorf("Content-Encoding = %q, want %q", got, c.encoding)
			}
			if got := r.Header().Get("Vary") == "Accept-Encoding"; got != c.vary {
				t.Errorf("Vary = %q, want Accept-Encoding: %v", r.Header().Get("Vary"), c.vary)
			}
			if c.mimeType != "" && r.Header().Get("Content-Type") != c.mimeType {
				t.Errorf("Content-Type = %q, want %q", r.Header().Get("Content-Type"), c.mimeType)
			}
		})
	}
}

func TestPrecompressedKeepsCachingAndHead(t *testing.T) {
	r := getEncoded("GET", "/assets/app-1.js", "br")
	if !strings.Contains(r.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("hashed assets stay cached for a year, got %q", r.Header().Get("Cache-Control"))
	}
	if r.Header().Get("Content-Length") != "5" {
		t.Errorf("Content-Length = %q, want the copy's length 5", r.Header().Get("Content-Length"))
	}
	head := getEncoded("HEAD", "/assets/app-1.js", "br")
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Encoding") != "br" {
		t.Errorf("HEAD: %d, %d body bytes, encoding %q", head.Code, head.Body.Len(), head.Header().Get("Content-Encoding"))
	}
	if r := getEncoded("GET", "/", "br"); r.Header().Get("Content-Encoding") != "" || r.Body.String() != "<html>app</html>" {
		t.Error("index.html is sent as it is")
	}
}

func TestAccepts(t *testing.T) {
	cases := []struct {
		header, coding string
		want           bool
	}{
		{"br", "br", true},
		{"gzip, deflate, br", "br", true},
		{"BR", "br", true},
		{"br;q=0.5", "br", true},
		{"br ; q=0", "br", false},
		{"br;q=0.0", "br", false},
		{"br;q=nope", "br", false},
		{"gzip", "br", false},
		{"*", "br", false},
		{"", "gzip", false},
		{"x-gzip", "gzip", false},
	}
	for _, c := range cases {
		if got := httpencoding.Accepts(c.header, c.coding); got != c.want {
			t.Errorf("httpencoding.Accepts(%q, %q) = %v, want %v", c.header, c.coding, got, c.want)
		}
	}
}

// Lists longer than any client sends are not read: the plain file is sent.
func TestLongHeaderListsAreNotRead(t *testing.T) {
	long := strings.Repeat("a,", 1<<19)
	encodings, tags := long+"br", long+`"x"`
	if n := testing.AllocsPerRun(5, func() { httpencoding.Accepts(encodings, "br") }); n > 0 {
		t.Errorf("%.0f allocations for the encodings", n)
	}
	if rec := getEncoded("GET", "/assets/app-1.js", encodings); rec.Body.String() != "raw js" || rec.Header().Get("Content-Encoding") != "" {
		t.Errorf("encoding %q, body %q", rec.Header().Get("Content-Encoding"), rec.Body)
	}
	if n := testing.AllocsPerRun(5, func() {
		if matchesETag(tags, `"x"`) {
			t.Error("a tag behind a megabyte of others matched")
		}
	}); n > 0 {
		t.Errorf("%.0f allocations for the tags", n)
	}
}
