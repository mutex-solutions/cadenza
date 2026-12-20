package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostCheckRefusesRebinding(t *testing.T) {
	h := checkHost([]string{"cadenza.example.com"}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	cases := map[string]int{
		"cadenza.example.com":              http.StatusOK,
		"CADENZA.example.com:443":          http.StatusOK,
		"127.0.0.1:8080":                   http.StatusOK,
		"[::1]:8080":                       http.StatusOK,
		"localhost:8080":                   http.StatusOK,
		"nas.local":                        http.StatusOK,
		"box.tail1234.ts.net":              http.StatusOK,
		"evil.example":                     http.StatusMisdirectedRequest,
		"evil.example:8080":                http.StatusMisdirectedRequest,
		"cadenza.example.com.evil.example": http.StatusMisdirectedRequest,
		"":                                 http.StatusMisdirectedRequest,
	}
	for host, want := range cases {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("Host %q: %d, want %d", host, w.Code, want)
		}
	}
}
