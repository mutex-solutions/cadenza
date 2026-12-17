package webapp

import (
	"mime"
	"path"
	"strconv"
	"strings"
)

// encoding is a compressed copy the web build writes next to an asset
// (client/tools/bundle-size: Brotli at its best quality, and gzip).
type encoding struct {
	ext  string // the copy's suffix: app.js.br
	name string // the Content-Encoding token
}

var (
	brotliCopy = encoding{".br", "br"}
	gzipCopy   = encoding{".gz", "gzip"}
)

// encodings are tried in order: Brotli is smaller, gzip is for clients that
// don't offer it (browsers offer Brotli only over HTTPS).
var encodings = []encoding{brotliCopy, gzipCopy}

// extraTypes are types the mime package doesn't know. A compressed reply
// can't be sniffed, so its type must come from the extension.
var extraTypes = map[string]string{".webmanifest": "application/manifest+json"}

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
// name with a quality above zero ("br", "br;q=0.5", not "br;q=0"). A bare
// "*" is not taken as consent: such a client gets the plain file.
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

// matchesETag reports whether an If-None-Match header names etag, comparing
// weakly as RFC 9110 asks for this header ("*" matches any).
func matchesETag(header, etag string) bool {
	for _, tag := range strings.Split(header, ",") {
		tag = strings.TrimPrefix(strings.TrimSpace(tag), "W/")
		if tag == "" {
			continue
		}
		if tag == "*" || tag == strings.TrimPrefix(etag, "W/") {
			return true
		}
	}
	return false
}
