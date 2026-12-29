package httpapi

import (
	"compress/gzip"
	"io"
	"net/http"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/pkg/httpencoding"
)

// Only inbox ids, library pages, what others shared and artifact reads opt in.
// Keep compression off by default, especially for authentication responses.
func readingJSON(w http.ResponseWriter, r *http.Request, v any) error {
	w.Header().Add("Vary", "Accept-Encoding")
	return sendJSON(w, http.StatusOK, v, httpencoding.Accepts(r.Header.Get("Accept-Encoding"), "gzip"))
}

// Keep the compressor's scratch space between reads, but not the response.
var compressors = sync.Pool{New: func() any {
	z, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	return z
}}

func writeCompressed(w http.ResponseWriter, body []byte) error {
	w.Header().Set("Content-Encoding", "gzip")
	z := compressors.Get().(*gzip.Writer)
	z.Reset(w)
	_, err := z.Write(body)
	closed := z.Close()
	z.Reset(io.Discard)
	compressors.Put(z)
	if err != nil {
		return err
	}
	return closed
}
