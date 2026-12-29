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
		{name: "X-Client-Ip public", remote: "172.17.0.1:5000", headers: map[string][]string{"X-Client-Ip": {"203.0.113.5"}}, want: false},
		{name: "Fly public", remote: "172.17.0.1:5000", headers: map[string][]string{"Fly-Client-Ip": {"203.0.113.5"}}, want: false},
		{name: "cluster client public", remote: "172.17.0.1:5000", headers: map[string][]string{"X-Cluster-Client-Ip": {"203.0.113.5"}}, want: false},
		{name: "original for public", remote: "172.17.0.1:5000", headers: map[string][]string{"X-Original-For": {"203.0.113.5:4000"}}, want: false},
		{name: "Envoy public", remote: "172.17.0.1:5000", headers: map[string][]string{"X-Envoy-External-Address": {"203.0.113.5"}}, want: false},
		{name: "CloudFront public", remote: "172.17.0.1:5000", headers: map[string][]string{"Cloudfront-Viewer-Address": {"203.0.113.5:4000"}}, want: false},
		{name: "written with an underscore", remote: "172.17.0.1:5000", headers: map[string][]string{"X_client_ip": {"203.0.113.5"}}, want: false},
		{name: "X-Client-Ip private", remote: "172.17.0.1:5000", headers: map[string][]string{"X-Client-Ip": {"192.168.1.20"}}, want: true},
		{name: "a home proxy's other headers", remote: "172.17.0.1:5000", headers: map[string][]string{"X-Forwarded-For": {"192.168.1.20"},
			"X-Real-Ip": {"192.168.1.20"}, "X-Forwarded-Proto": {"https"}, "X-Forwarded-Host": {"cadenza.home"}, "X-Forwarded-Port": {"443"},
			"X-Forwarded-Server": {"traefik"}, "Via": {"1.1 Caddy"}}, want: true},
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
