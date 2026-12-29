package linkbase

import (
	"context"
	"crypto/tls"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestFromRequest(t *testing.T) {
	proxy := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	cases := []struct {
		name    string
		host    string
		remote  string
		tls     bool
		proto   string
		fwdHost string
		trusted []netip.Prefix
		want    string
	}{
		{name: "LAN address", host: "192.168.100.102:18580", remote: "192.168.100.7:5000", want: "http://192.168.100.102:18580"},
		{name: "upper case host", host: "Box.LAN:8080", remote: "192.168.1.2:1", want: "http://box.lan:8080"},
		{name: "IPv6", host: "[fd00::1]:8080", remote: "[fd00::2]:1", want: "http://[fd00::1]:8080"},
		{name: "TLS", host: "box.ts.net", remote: "100.64.0.9:1", tls: true, want: "https://box.ts.net"},
		{name: "forwarded headers from a stranger are ignored", host: "192.168.1.5:8080", remote: "192.168.1.9:1",
			proto: "https", fwdHost: "evil.test", trusted: proxy, want: "http://192.168.1.5:8080"},
		{name: "forwarded headers ignored with no trusted proxies", host: "192.168.1.5:8080", remote: "10.0.0.2:1",
			proto: "https", fwdHost: "evil.test", want: "http://192.168.1.5:8080"},
		{name: "trusted proxy", host: "127.0.0.1:8080", remote: "10.0.0.2:1", proto: "https, http",
			fwdHost: "Box.Lan, other.test", trusted: proxy, want: "https://box.lan"},
		{name: "trusted proxy with a bad proto keeps the connection's", host: "127.0.0.1:8080", remote: "10.0.0.2:1",
			proto: "gopher", trusted: proxy, want: "http://127.0.0.1:8080"},
		{name: "host with a path", host: "box.lan/x", remote: "192.168.1.2:1", want: ""},
		{name: "host with user info", host: "me@box.lan", remote: "192.168.1.2:1", want: ""},
		{name: "empty host", host: "", remote: "192.168.1.2:1", want: ""},
		{name: "port only", host: ":8080", remote: "192.168.1.2:1", want: ""},
		{name: "forwarded host with a query", host: "box.lan", remote: "10.0.0.2:1", fwdHost: "a.test?x=1",
			trusted: proxy, want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/v1/files/x", nil)
			r.Host, r.RemoteAddr = c.host, c.remote
			if c.tls {
				r.TLS = &tls.ConnectionState{}
			}
			if c.proto != "" {
				r.Header.Set("X-Forwarded-Proto", c.proto)
			}
			if c.fwdHost != "" {
				r.Header.Set("X-Forwarded-Host", c.fwdHost)
			}
			if got := FromRequest(r, c.trusted); got != c.want {
				t.Errorf("FromRequest = %q, want %q", got, c.want)
			}
		})
	}
}

func TestContext(t *testing.T) {
	ctx := context.Background()
	if got := From(ctx); got != "" {
		t.Errorf("From(empty) = %q", got)
	}
	if got := From(With(ctx, "http://192.168.1.2:8080")); got != "http://192.168.1.2:8080" {
		t.Errorf("From = %q", got)
	}
}

func TestEmptyFileBaseOverridesTheGeneralBase(t *testing.T) {
	ctx := With(t.Context(), "https://client.example")
	if Files(ctx) != From(ctx) {
		t.Fatal("missing default file base")
	}
	if got := Files(WithFiles(ctx, "")); got != "" {
		t.Fatalf("explicit empty base = %q", got)
	}
}
