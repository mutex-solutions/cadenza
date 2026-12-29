package privatesource

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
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

// A forwarding list longer than any row of proxies is not read to its end,
// in one header or in many.
func TestRequestReadsNoEndlessForwardingList(t *testing.T) {
	ask := func(want bool, name string, values ...string) float64 {
		r := &http.Request{RemoteAddr: "127.0.0.1:5000", Header: http.Header{name: values}}
		return testing.AllocsPerRun(5, func() {
			if got := Request(r); got != want {
				t.Errorf("%s of %d values: %v, want %v", name, len(values), got, want)
			}
		})
	}
	ask(true, "X-Forwarded-For", strings.TrimSuffix(strings.Repeat("fd00:1111:2222:3333:4444:5555:6666:7777, ", 100), ", "))
	if n := ask(false, "X-Forwarded-For", strings.Repeat("::1,", 250_000)+"::1"); n > 10 {
		t.Errorf("%.0f allocations for a list of 1 MB", n)
	}
	if n := ask(false, "Forwarded", slices.Repeat([]string{"for=10.0.0.1"}, 50_000)...); n > 10_000 {
		t.Errorf("%.0f allocations for 50,000 headers", n)
	}
}
