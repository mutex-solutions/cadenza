package webapp

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// encoding is a compressed copy the web build writes next to an asset
// (web/tools/bundle-size: Brotli at its best quality, and gzip).
type encoding struct {
	ext  string // the copy's suffix: app.js.br
	name string // the Content-Encoding token
}

// encodings are tried in order: Brotli is smaller, gzip is for clients that
// don't offer it (browsers offer Brotli only over HTTPS).
var encodings = []encoding{{".br", "br"}, {".gz", "gzip"}}

// extraTypes are types the mime package doesn't know. A compressed reply
// can't be sniffed, so its type must come from the extension.
var extraTypes = map[string]string{".webmanifest": "application/manifest+json"}

// static serves the build's files, preferring their pre-compressed copies.
type static struct {
	files fs.FS
	plain http.Handler // serves a file as it is
}

// serve sends the file at p (relative to files), or its pre-compressed copy
// when the client accepts that encoding. Any reply for a file that has a copy
// varies by Accept-Encoding, so caches keep the two apart.
func (s static) serve(w http.ResponseWriter, r *http.Request, p string) {
	hasCopy := false
	for _, enc := range encodings {
		if _, err := fs.Stat(s.files, p+enc.ext); err != nil {
			continue
		}
		hasCopy = true
		if accepts(r.Header.Get("Accept-Encoding"), enc.name) && s.serveEncoded(w, r, p, enc) {
			return
		}
	}
	if hasCopy {
		w.Header().Add("Vary", "Accept-Encoding")
	}
	s.plain.ServeHTTP(w, r)
}

// serveEncoded sends p's compressed copy whole (no ranges: browsers fetch
// scripts and styles whole); false if it can't be opened, so the caller sends
// the file itself.
func (s static) serveEncoded(w http.ResponseWriter, r *http.Request, p string, enc encoding) bool {
	f, err := s.files.Open(p + enc.ext)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false
	}
	h := w.Header()
	h.Set("Content-Type", contentType(p))
	h.Set("Content-Encoding", enc.name)
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	h.Add("Vary", "Accept-Encoding")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		// The status is sent; a failed copy means the client went away.
		io.Copy(w, f) //nolint:errcheck // nothing left to report to a client that hung up
	}
	return true
}

// contentType is the type of the uncompressed file, from its extension.
func contentType(p string) string {
	ext := path.Ext(p)
	if t, ok := extraTypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}

// accepts reports whether an Accept-Encoding header allows coding: listed by
// name with a quality above zero ("br", "br;q=0.5", not "br;q=0").
func accepts(header, coding string) bool {
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(name), coding) {
			continue
		}
		return quality(params) > 0
	}
	return false
}

// quality reads q from an Accept-Encoding entry's parameters: 1 when absent,
// 0 when unreadable, so a malformed header gets the uncompressed file.
func quality(params string) float64 {
	for _, p := range strings.Split(params, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "q") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0
		}
		return q
	}
	return 1
}
