package weborigin

import (
	"net/http/httptest"
	"testing"
)

func TestSameComparesSchemeHostAndPort(t *testing.T) {
	r := httptest.NewRequest("POST", "https://cadenza.test/api/v1/x", nil)
	cases := map[string]bool{
		"https://cadenza.test":      true,
		"https://cadenza.test:443":  true,
		"https://CADENZA.test":      true,
		"http://cadenza.test":       false,
		"https://cadenza.test:8443": false,
		"https://evil.test":         false,
		"https://cadenza.test/x":    false,
		"%":                         false,
	}
	for origin, want := range cases {
		if got := Same(r, origin, false); got != want {
			t.Errorf("%q: got %v, want %v", origin, got, want)
		}
	}
	forwarded := httptest.NewRequest("POST", "http://cadenza.test/api/v1/x", nil)
	forwarded.Header.Set("X-Forwarded-Proto", "https")
	if !Same(forwarded, "https://cadenza.test", false) {
		t.Error("a proxy's X-Forwarded-Proto sets the scheme")
	}
	if Same(forwarded, "http://cadenza.test", false) {
		t.Error("plain http does not match a forwarded https request")
	}
	local := httptest.NewRequest("POST", "http://cadenza.test/api/v1/x", nil)
	local.URL.Scheme = "" // as a server request's URL has no scheme
	if !Same(local, "https://cadenza.test", true) {
		t.Error("the server's https setting is the fallback scheme")
	}
}
