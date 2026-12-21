package publicpage

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
)

// /p/ and /s/ are limited per address: past the limit, 429 with
// Retry-After and a page saying when, and other addresses are unaffected.
func TestViewsAreRateLimited(t *testing.T) {
	e := testkit.New(t)
	pages := New(Deps{Sharing: e.Sharing, Access: e.Access, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	get := func(path, ip string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://cadenza.test"+path, nil)
		r.RemoteAddr = ip + ":1234"
		w := httptest.NewRecorder()
		pages.ServeHTTP(w, r)
		return w
	}
	if w := get("/s/doesnotexist00000000000000", "198.51.100.9"); w.Code != http.StatusNotFound {
		t.Errorf("missing person link: %d", w.Code)
	}
	for i := range viewsPerMinute {
		if w := get("/p/nope", "198.51.100.7"); w.Code != http.StatusNotFound {
			t.Fatalf("view %d: %d", i, w.Code)
		}
	}
	w := get("/s/nope", "198.51.100.7")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("over the limit: %d %q", w.Code, w.Header().Get("Retry-After"))
	}
	if w := get("/p/nope", "198.51.100.8"); w.Code != http.StatusNotFound {
		t.Fatalf("another address: %d", w.Code)
	}
}
