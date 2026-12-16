package privatesource

import (
	"net/http"
	"net/netip"
	"testing"
)

func TestAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "10.1.2.3": true, "192.168.1.20": true, "172.16.0.1": true,
		"169.254.1.2": true, "100.101.102.103": true, "fd12::1": true, "fe80::1": true,
		"8.8.8.8": false, "2001:4860::8888": false, "100.128.0.1": false, "::ffff:10.0.0.1": true,
	} {
		if got := Addr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Addr(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestRequest(t *testing.T) {
	cases := []struct {
		name    string
		remote  string
		headers map[string][]string
		want    bool
	}{
		{name: "loopback", remote: "127.0.0.1:5000", want: true},
		{name: "private LAN", remote: "192.168.1.9:5000", want: true},
		{name: "IPv6 ULA", remote: "[fd00::2]:5000", want: true},
		{name: "public remote", remote: "203.0.113.5:5000", want: false},
		{name: "invalid remote", remote: "not-an-address", want: false},
		{name: "forwarded public", remote: "127.0.0.1:5000", headers: map[string][]string{"X-Forwarded-For": {"203.0.113.9"}}, want: false},
		{name: "forwarded private after public", remote: "127.0.0.1:5000", headers: map[string][]string{"X-Forwarded-For": {"203.0.113.9, 10.0.0.4"}}, want: false},
		{name: "forwarded private only", remote: "127.0.0.1:5000", headers: map[string][]string{"X-Forwarded-For": {"10.0.0.4, 192.168.0.2"}}, want: true},
		{name: "Forwarded header private", remote: "127.0.0.1:5000", headers: map[string][]string{"Forwarded": {`for="[fd00::9]:443";proto=https`}}, want: true},
		{name: "Forwarded header public", remote: "127.0.0.1:5000", headers: map[string][]string{"Forwarded": {`for=203.0.113.7`}}, want: false},
		{name: "Cloudflare public", remote: "127.0.0.1:5000", headers: map[string][]string{"Cf-Connecting-Ip": {"198.51.100.1"}}, want: false},
		{name: "unknown for", remote: "127.0.0.1:5000", headers: map[string][]string{"Forwarded": {"for=unknown"}}, want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &http.Request{RemoteAddr: c.remote, Header: http.Header{}}
			for k, vs := range c.headers {
				for _, v := range vs {
					r.Header.Add(k, v)
				}
			}
			if got := Request(r); got != c.want {
				t.Fatalf("Request(%+v) = %v, want %v", c, got, c.want)
			}
		})
	}
}

func TestClient(t *testing.T) {
	cases := []struct {
		name    string
		remote  string
		headers map[string]string
		want    string
	}{
		{name: "peer", remote: "192.168.1.9:5000", want: "192.168.1.9"},
		{name: "mapped peer", remote: "[::ffff:10.0.0.3]:5000", want: "10.0.0.3"},
		{name: "first forwarded", remote: "127.0.0.1:5000", headers: map[string]string{"X-Forwarded-For": "10.0.0.4, 192.168.0.2"}, want: "10.0.0.4"},
		{name: "Forwarded for", remote: "127.0.0.1:5000", headers: map[string]string{"Forwarded": `proto=https;for="[fd00::9]:443"`}, want: "fd00::9"},
		{name: "unparseable forwarded falls back to peer", remote: "127.0.0.1:5000", headers: map[string]string{"X-Forwarded-For": "unknown"}, want: "127.0.0.1"},
		{name: "invalid peer", remote: "nope", want: "invalid IP"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &http.Request{RemoteAddr: c.remote, Header: http.Header{}}
			for k, v := range c.headers {
				r.Header.Set(k, v)
			}
			if got := Client(r).String(); got != c.want {
				t.Fatalf("Client = %s, want %s", got, c.want)
			}
		})
	}
}
