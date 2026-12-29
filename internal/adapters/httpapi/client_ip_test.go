package httpapi

import (
	"net/http/httptest"
	"net/netip"
	"runtime"
	"strings"
	"testing"
)

func TestClientIP(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	cases := []struct {
		name, remote, xff string
		trusted           []netip.Prefix
		want              string
	}{
		{"no proxies: the header is ignored", "203.0.113.9:4000", "198.51.100.1", nil, "203.0.113.9"},
		{"an untrusted peer can't set it", "203.0.113.9:4000", "198.51.100.1", proxies, "203.0.113.9"},
		{"behind a trusted proxy", "10.1.2.3:4000", "198.51.100.1", proxies, "198.51.100.1"},
		{"the client's own entries are skipped", "10.1.2.3:4000", "1.2.3.4, 198.51.100.1", proxies, "198.51.100.1"},
		{"a chain of trusted proxies", "10.1.2.3:4000", "198.51.100.1, 10.9.9.9", proxies, "198.51.100.1"},
		{"IPv6 proxy", "[::1]:4000", "2001:db8::7", proxies, "2001:db8::7"},
		{"garbage in the header", "10.1.2.3:4000", "nonsense", proxies, "10.1.2.3"},
		{"no header", "10.1.2.3:4000", "", proxies, "10.1.2.3"},
		{"only proxies", "10.1.2.3:4000", "10.9.9.9, 10.8.8.8", proxies, "10.1.2.3"},
		{"an empty entry", "10.1.2.3:4000", "198.51.100.1,", proxies, "10.1.2.3"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/api/v1/login", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r, c.trusted); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The proxies' own entries are the last ones: what the client wrote before
// them is not read, in one header or in several.
func TestClientIPReadsOnlyTheLastHops(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	long := strings.Repeat("1.2.3.4,", 100_000)
	for name, values := range map[string][]string{
		"one header":      {long + "198.51.100.1, 10.9.9.9"},
		"several headers": {long, "198.51.100.1", "10.9.9.9"},
	} {
		r := httptest.NewRequest("POST", "/api/v1/login", nil)
		r.RemoteAddr = "10.1.2.3:4000"
		r.Header["X-Forwarded-For"] = values
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		got := clientIP(r, proxies)
		runtime.ReadMemStats(&after)
		if got != "198.51.100.1" {
			t.Errorf("%s: %q", name, got)
		}
		if n := after.TotalAlloc - before.TotalAlloc; n > 100_000 {
			t.Errorf("%s: %d bytes of memory for one address", name, n)
		}
	}
}

func TestLoopbackRequiresDirectRequest(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:8000"
	if !loopback(r) {
		t.Fatal("direct request not recognized")
	}
	for _, name := range []string{"Via", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Originating-IP", "CF-Ray", "X-Envoy-External-Address", "X-Forwarded-For"} {
		r.Header.Set(name, "")
		r.Header.Add(name, "example")
		if loopback(r) {
			t.Errorf("%s treated as direct", name)
		}
		r.Header.Del(name)
	}
}
