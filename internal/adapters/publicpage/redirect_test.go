package publicpage

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// File links redirect only to this server and object storage.
func TestRedirectsOnlyToFileOrigins(t *testing.T) {
	p := New(Deps{Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		FileOrigins: []string{"https://cadenza.test", "https://s3.test", "https://*.s3.test"}})
	for target, ok := range map[string]bool{
		"https://cadenza.test/blob/ab?sig=1":   true,
		"https://bucket.s3.test/ab?X-Amz=1":    true,
		"https://s3.test/bucket/ab":            true,
		"https://evil.test/ab":                 false,
		"https://s3.test.evil.test/ab":         false,
		"http://cadenza.test/blob/ab":          false,
		"https://user@cadenza.test/blob/ab":    false,
		"//evil.test/ab":                       false,
		"javascript:alert(1)":                  false,
		"https://cadenza.test.evil.test/blob/": false,
	} {
		w := httptest.NewRecorder()
		p.redirect(w, target)
		if got := w.Code == http.StatusFound; got != ok {
			t.Errorf("%s: redirected %v, want %v (%d)", target, got, ok, w.Code)
		}
		if ok && w.Header().Get("Location") != target {
			t.Errorf("%s: location %q", target, w.Header().Get("Location"))
		}
	}
}
