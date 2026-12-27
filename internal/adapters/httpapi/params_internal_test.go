package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestPathIDsNeedNoExtraAllocations(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/threads/t1", nil)
	r.SetPathValue("id", "t1")
	w := httptest.NewRecorder()
	allocs := func(path string) float64 {
		called := false
		h := new(API).wrap(spec.Endpoint{Path: path, Auth: spec.AuthNone}, func(http.ResponseWriter, *http.Request, *accessdomain.Principal) error {
			called = true
			return nil
		})
		n := testing.AllocsPerRun(100, func() { h.ServeHTTP(w, r) })
		if !called {
			t.Fatal("request did not reach the handler")
		}
		return n
	}
	if extra := allocs("/api/v1/threads/{id}") - allocs("/api/v1/threads"); extra > 0 {
		t.Errorf("checking a path id added %.0f allocations per request", extra)
	}
}
