package webapp

import (
	"compress/gzip"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/httpencoding"
)

type static struct {
	files fs.FS
}

// serve sends p as the best representation the client accepts: the Brotli
// or gzip copy as it is, else the file itself, else the gzip copy inflated
// on the fly (when the file was pruned from the binary). Replies for a file
// with copies vary by Accept-Encoding; revalidated files carry an ETag and
// answer a matching If-None-Match with 304.
func (s static) serve(w http.ResponseWriter, r *http.Request, p string, e *entry) {
	h := w.Header()
	if e.br || e.gz {
		h.Add("Vary", "Accept-Encoding")
	}
	enc := chooseEncoding(r.Header.Get("Accept-Encoding"), e)
	if tag := e.etag(enc.name); tag != "" {
		if p == "index.html" {
			tag = policyTag(tag, h.Get("Content-Security-Policy"))
		}
		h.Set("ETag", tag)
		if inm := r.Header.Get("If-None-Match"); inm != "" && matchesETag(inm, tag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	switch {
	case enc.name != "" || e.raw:
		s.send(w, r, p, enc)
	default:
		s.inflate(w, r, p, e.size)
	}
}

// policyTag is tag for a page sent with policy. Some browsers keep the policy
// they have when a page is not modified, so another policy is another page.
func policyTag(tag, policy string) string {
	if policy == "" {
		return tag
	}
	h := fnv.New64a()
	h.Write([]byte(policy))
	return fmt.Sprintf(`%s-%x"`, strings.TrimSuffix(tag, `"`), h.Sum64())
}

// chooseEncoding picks the first copy the entry has and the client accepts;
// the zero encoding means the plain file.
func chooseEncoding(acceptEncoding string, e *entry) encoding {
	for _, enc := range encodings {
		if e.hasCopy(enc) && httpencoding.Accepts(acceptEncoding, enc.name) {
			return enc
		}
	}
	return encoding{}
}

// send writes p's copy in encoding enc (the file itself for the zero
// encoding) whole, as it is embedded. Ranges are ignored (a full 200 is a
// valid answer): browsers fetch scripts, styles and icons whole.
func (s static) send(w http.ResponseWriter, r *http.Request, p string, enc encoding) {
	f, err := s.files.Open(p + enc.ext)
	if err != nil {
		unavailable(w)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		unavailable(w)
		return
	}
	writeHead(w, p, enc.name, st.Size())
	if r.Method != http.MethodHead {
		// The status is sent; a failed copy means the client went away.
		io.Copy(w, f) //nolint:errcheck // nothing left to report to a client that hung up
	}
}

// inflate sends p, pruned from the binary, by decompressing its gzip copy as
// it streams, for the rare client that accepts no encoding. size is the
// uncompressed length from the catalog.
func (s static) inflate(w http.ResponseWriter, r *http.Request, p string, size int64) {
	f, err := s.files.Open(p + gzipCopy.ext)
	if err != nil {
		unavailable(w)
		return
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		unavailable(w)
		return
	}
	defer zr.Close()
	writeHead(w, p, "", size)
	if r.Method != http.MethodHead {
		// Never more than the announced length; the status is sent, so a
		// failed copy has no one left to report to.
		io.CopyN(w, zr, size) //nolint:errcheck // see above
	}
}

// unavailable reports a file that cannot be read, dropping the caching and
// negotiation headers already set for the file so the error isn't cached or
// revalidated as if it were the file.
func unavailable(w http.ResponseWriter) {
	h := w.Header()
	h.Del("Cache-Control")
	h.Del("ETag")
	h.Del("Vary")
	http.Error(w, "web app file unreadable", http.StatusInternalServerError)
}

func writeHead(w http.ResponseWriter, p, contentEncoding string, length int64) {
	h := w.Header()
	h.Set("Content-Type", contentType(p))
	if contentEncoding != "" {
		h.Set("Content-Encoding", contentEncoding)
	}
	h.Set("Content-Length", strconv.FormatInt(length, 10))
	w.WriteHeader(http.StatusOK)
}
