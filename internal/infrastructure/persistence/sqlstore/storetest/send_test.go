package storetest

import (
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Another test's server ends at the worst moment: the answer to an upload is
// there, and not handed over yet.
func TestAnUploadOutlivesTheServersOfOtherTests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	ends := 0
	ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{PutIdleConn: func(error) {
		ends++
		httptest.NewServer(http.NotFoundHandler()).Close()
	}})
	for range 50 {
		if status, err := send(ctx, files.Upload{Method: http.MethodPut, URL: srv.URL}, []byte("a file")); err != nil || status != http.StatusOK {
			t.Fatalf("after %d servers that ended: %d, %v", ends, status, err)
		}
	}
	if ends == 0 {
		t.Error("no server ended meanwhile")
	}
}
