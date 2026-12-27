package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFrameDocument(t *testing.T) {
	s := new(Server)
	h := s.secure(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }), func() bool { return false })
	for _, tc := range []struct {
		path, dest string
		want       int
	}{{"/api/v1/version", "iframe", 403}, {"/", "iframe", 403}, {"/page-frame.html", "iframe", 204}, {"/", "document", 204}} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.Header.Set("Sec-Fetch-Dest", tc.dest)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s %s got %d want %d", tc.dest, tc.path, w.Code, tc.want)
		}
	}
}
