package webapp

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// gzipped compresses data as the build does.
func gzipped(t *testing.T, data string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if _, err := zw.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// script is the content of the pruned files below.
var script = strings.Repeat("console.log('cadenza');\n", 200)

// prunedApp is a build as embedded in the binary: compressible files keep
// only their .br and .gz copies; small files and images stay as they are.
func prunedApp(t *testing.T) fstest.MapFS {
	gz := gzipped(t, script)
	return fstest.MapFS{
		"index.html":          {Data: []byte("<html>app</html>")},
		"assets/app-1.js.br":  {Data: []byte("brotli bytes")},
		"assets/app-1.js.gz":  {Data: gz},
		"sw.js.br":            {Data: []byte("sw brotli")},
		"sw.js.gz":            {Data: gz},
		"icon-192.png":        {Data: []byte("png")},
		"assets/lonely.js.br": {Data: []byte("no gzip copy, no file")},
	}
}

func request(h http.Handler, method, path string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPrunedFileThreeWays(t *testing.T) {
	h := handler(prunedApp(t))
	gzLen := strconv.Itoa(len(gzipped(t, script)))
	cases := []struct {
		name, accept, encoding, body, length string
	}{
		{"brotli as it is", "gzip, br", "br", "brotli bytes", "12"},
		{"gzip as it is", "gzip", "gzip", string(gzipped(t, script)), gzLen},
		{"no encoding: inflated on the fly", "", "", script, strconv.Itoa(len(script))},
		{"star is not consent: inflated", "*", "", script, strconv.Itoa(len(script))},
	}
	for _, c := range cases {
		for _, method := range []string{"GET", "HEAD"} {
			t.Run(c.name+" "+method, func(t *testing.T) {
				r := request(h, method, "/assets/app-1.js", "Accept-Encoding", c.accept)
				if r.Code != 200 {
					t.Fatalf("status %d", r.Code)
				}
				hd := r.Header()
				if hd.Get("Content-Encoding") != c.encoding || hd.Get("Content-Length") != c.length {
					t.Errorf("encoding %q length %q, want %q %q", hd.Get("Content-Encoding"), hd.Get("Content-Length"), c.encoding, c.length)
				}
				if hd.Get("Vary") != "Accept-Encoding" || hd.Get("Content-Type") != "text/javascript; charset=utf-8" {
					t.Errorf("Vary %q, Content-Type %q", hd.Get("Vary"), hd.Get("Content-Type"))
				}
				want := c.body
				if method == "HEAD" {
					want = ""
				}
				if r.Body.String() != want {
					t.Errorf("body: got %d bytes, want %d", r.Body.Len(), len(want))
				}
			})
		}
	}
}

func TestRangeGetsTheWholeReply(t *testing.T) {
	h := handler(prunedApp(t))
	for _, accept := range []string{"br", ""} {
		r := request(h, "GET", "/assets/app-1.js", "Accept-Encoding", accept, "Range", "bytes=0-3")
		if r.Code != 200 || r.Header().Get("Content-Range") != "" || r.Body.Len() < 12 {
			t.Errorf("accept %q: %d, Content-Range %q, %d bytes; want a full 200", accept, r.Code, r.Header().Get("Content-Range"), r.Body.Len())
		}
	}
}

func TestCompressedCopiesAreNotURLs(t *testing.T) {
	h := handler(prunedApp(t))
	for _, p := range []string{"/assets/app-1.js.br", "/assets/app-1.js.gz", "/sw.js.gz", "/assets/lonely.js", "/assets/lonely.js.br"} {
		if r := request(h, "GET", p, "Accept-Encoding", "br, gzip"); r.Code != 404 {
			t.Errorf("%s: %d, want 404", p, r.Code)
		}
	}
	if r := request(h, "GET", "/icon-192.png", "Accept-Encoding", "br"); r.Code != 200 || r.Body.String() != "png" || r.Header().Get("Vary") != "" {
		t.Errorf("a file without copies is sent as it is: %d %q Vary %q", r.Code, r.Body, r.Header().Get("Vary"))
	}
}

func TestDamagedGzipCopyFailsLoudly(t *testing.T) {
	good := gzipped(t, script)
	badHeader := append([]byte(nil), good...)
	badHeader[0] = 0
	badLength := append([]byte(nil), good...)
	binary.LittleEndian.PutUint32(badLength[len(badLength)-4:], 1)
	cases := []struct {
		name string
		data []byte
	}{
		{"too short", []byte("short")},
		{"bad header", badHeader},
		{"truncated body", good[:len(good)-4]},
		{"length differs from trailer", badLength},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := handler(fstest.MapFS{"index.html": {Data: []byte("x")}, "a.js.gz": {Data: c.data}})
			if r := request(h, "GET", "/"); r.Code != 500 || !strings.Contains(r.Body.String(), "a.js") {
				t.Fatalf("got %d %q", r.Code, r.Body)
			}
		})
	}
}

func TestRealCompressedFilesAreNotInCatalog(t *testing.T) {
	files := fstest.MapFS{
		"index.html":        {Data: []byte("<html>app</html>")},
		"sample.tar.gz":     {Data: gzipped(t, "real archive")},
		"movie.br":          {Data: []byte("brotli bytes")},
		"assets/data.js":    {Data: []byte("console.log(1)")},
		"assets/data.js.gz": {Data: gzipped(t, "console.log(1)")},
	}
	cat, err := buildCatalog(files)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"sample.tar", "movie", "sample.tar.gz", "movie.br"} {
		if cat[p] != nil {
			t.Errorf("%s is in the catalog", p)
		}
	}
	if e := cat["assets/data.js"]; e == nil || !e.raw || !e.gz {
		t.Errorf("a compressed copy of a compressed type was dropped: %+v", e)
	}
	h := handler(files)
	for _, p := range []string{"/sample.tar.gz", "/movie.br"} {
		if r := request(h, "GET", p); r.Code != 404 {
			t.Errorf("%s: %d, want 404", p, r.Code)
		}
	}
}

func TestFileErrorsClearCacheHeaders(t *testing.T) {
	cases := []struct {
		name, accept, target, missing string
	}{
		{"send", "gzip", "/sw.js", "sw.js.gz"},
		{"inflate", "", "/sw.js", "sw.js.gz"},
		{"immutable send", "gzip", "/assets/app-1.js", "assets/app-1.js.gz"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := prunedApp(t)
			h := handler(files)
			delete(files, c.missing)
			r := request(h, "GET", c.target, "Accept-Encoding", c.accept)
			if r.Code != 500 {
				t.Fatalf("status %d, want 500", r.Code)
			}
			for _, hdr := range []string{"Cache-Control", "ETag", "Vary"} {
				if got := r.Header().Get(hdr); got != "" {
					t.Errorf("error reply kept %s = %q", hdr, got)
				}
			}
		})
	}
}

func TestGzipSizeFromTrailer(t *testing.T) {
	cat, err := buildCatalog(prunedApp(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := cat["assets/app-1.js"].size; got != int64(len(script)) {
		t.Fatalf("size %d, want %d", got, len(script))
	}
	if cat["assets/lonely.js"] != nil {
		t.Error("a lone Brotli copy can't be sent to every client, so it isn't served")
	}
}

// The diagram script is embedded as gzip only; every Accept-Encoding gets a
// whole copy that inflates to the script: the gzip copy to clients that take
// gzip (Brotli-only ones included, as they don't accept gzip), else the file
// inflated on the fly.
func TestGzipOnlyFileServesEveryClient(t *testing.T) {
	gz := gzipped(t, script)
	h := handler(fstest.MapFS{
		"index.html":                  {Data: []byte("<html>app</html>")},
		"viewer/viewer-diagram.js.gz": {Data: gz},
	})
	cases := []struct {
		accept, encoding, length string
	}{
		{"br", "", strconv.Itoa(len(script))},
		{"gzip, deflate, br", "gzip", strconv.Itoa(len(gz))},
		{"gzip", "gzip", strconv.Itoa(len(gz))},
		{"br;q=0, gzip", "gzip", strconv.Itoa(len(gz))},
		{"identity", "", strconv.Itoa(len(script))},
		{"", "", strconv.Itoa(len(script))},
	}
	for _, c := range cases {
		for _, method := range []string{"GET", "HEAD"} {
			t.Run(c.accept+" "+method, func(t *testing.T) {
				r := request(h, method, "/viewer/viewer-diagram.js", "Accept-Encoding", c.accept)
				if r.Code != 200 {
					t.Fatalf("status %d", r.Code)
				}
				hd := r.Header()
				if hd.Get("Content-Encoding") != c.encoding || hd.Get("Content-Length") != c.length {
					t.Errorf("encoding %q length %q, want %q %q", hd.Get("Content-Encoding"), hd.Get("Content-Length"), c.encoding, c.length)
				}
				if hd.Get("Vary") != "Accept-Encoding" || hd.Get("Cache-Control") != cacheRevalidate {
					t.Errorf("Vary %q, Cache-Control %q", hd.Get("Vary"), hd.Get("Cache-Control"))
				}
				if method == "HEAD" {
					return
				}
				body := r.Body.Bytes()
				if hd.Get("Content-Encoding") == "gzip" {
					zr, err := gzip.NewReader(bytes.NewReader(body))
					if err != nil {
						t.Fatalf("gzip body: %v", err)
					}
					if body, err = io.ReadAll(zr); err != nil {
						t.Fatalf("gzip body: %v", err)
					}
				}
				if string(body) != script {
					t.Errorf("body: got %d bytes, want %d", len(body), len(script))
				}
			})
		}
	}
}
