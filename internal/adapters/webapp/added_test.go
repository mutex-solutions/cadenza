package webapp

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestAddedServersAreOnlyPlainOrigins(t *testing.T) {
	for cookie, want := range map[string][]string{
		"": nil,
		"https://a.example|https://b.example:8443+https://files.example":                                                 {"https://a.example", "https://b.example:8443", "https://files.example"},
		"http://localhost:7380|http://127.0.0.1:9000":                                                                    {"http://localhost:7380", "http://127.0.0.1:9000"},
		"http://a.example|https:|*|https://*.example|https://a.example/x|https://a.example 'unsafe-inline'|javascript:1": nil,
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", sourcesCookie+"="+cookie)
		if got := AddedServers(r); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", cookie, got, want)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Cookie", sourcesCookie+"="+strings.Repeat("https://a.example|", 100))
	if got := AddedServers(r); len(got) != maxAdded {
		t.Errorf("%d origins, want at most %d", len(got), maxAdded)
	}
}
