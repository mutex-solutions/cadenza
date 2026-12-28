package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
)

func TestDiskFilesSkipTheAppPolicy(t *testing.T) {
	h := new(Server).secure(http.NotFoundHandler(), func() bool {
		t.Error("built the app policy for a disk file")
		return false
	})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, diskblob.PathPrefix+"file", nil))
}

func TestDisabledWebSourcesIgnoreCookieWithoutParsingIt(t *testing.T) {
	h := new(Server).secure(http.NotFoundHandler(), func() bool { return true })
	cost := func(cookie string) float64 {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/threads", nil)
		if cookie != "" {
			r.Header.Set("Cookie", cookie)
		}
		return testing.AllocsPerRun(100, func() { h.ServeHTTP(httptest.NewRecorder(), r) })
	}
	if extra := cost("cadenza_sources=https://one.example|https://two.example") - cost(""); extra > 0 {
		t.Errorf("disabled web sources added %.0f allocations for an unused cookie", extra)
	}
}

func TestObjectStorageKeepsAppPolicyOnBlobPath(t *testing.T) {
	s := &Server{cfg: Config{S3: S3Config{Bucket: "files", PublicEndpoint: "https://files.example.com"}}}
	h := s.secure(http.NotFoundHandler(), func() bool { return true })
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, diskblob.PathPrefix+"page", nil))
	if w.Header().Get("Content-Security-Policy") != s.contentSecurityPolicy(true, nil) {
		t.Error("missing app policy")
	}
}
