package webapp

import (
	"mime"
	"path"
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

// maxETags is room for more tags than a cache keeps of one file. A longer
// list matches none, and the file is sent whole.
const maxETags = 4 << 10

// matchesETag reports whether an If-None-Match header names etag, comparing
// weakly as RFC 9110 asks for this header ("*" matches any).
func matchesETag(header, etag string) bool {
	if len(header) > maxETags {
		return false
	}
	for tag := range strings.SplitSeq(header, ",") {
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
