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

// The servers of a host's other ports each have their own list.
func TestAddedServersFollowThePort(t *testing.T) {
	for host, want := range map[string]string{"localhost": "https://a.example", "localhost:7380": "https://b.example", "[::1]:7381": "https://c.example"} {
		r := httptest.NewRequest("GET", "http://"+host+"/", nil)
		r.Header.Set("Cookie", "cadenza_sources=https://a.example; cadenza_sources_7380=https://b.example; cadenza_sources_7381=https://c.example")
		if got := AddedServers(r); !slices.Equal(got, []string{want}) {
			t.Errorf("%s: %q, want %q", host, got, want)
		}
	}
}
