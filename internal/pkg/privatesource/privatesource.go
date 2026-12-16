package privatesource

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// tailscale is Tailscale's address range (carrier-grade NAT space).
var tailscale = netip.MustParsePrefix("100.64.0.0/10")

// forwardHeaders name the client in front of a proxy.
var forwardHeaders = []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded", "Cf-Connecting-Ip", "True-Client-Ip"}

// Addr reports whether ip is reachable only from this computer or a private
// network.
func Addr(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || tailscale.Contains(ip)
}

// Request reports whether a request came from a private address and was not
// forwarded from a public one. Every forwarding header must name only private
// addresses, so an attacker cannot hide a public origin behind a local proxy.
func Request(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !Addr(ip) {
		return false
	}
	for _, h := range forwardHeaders {
		for _, v := range r.Header.Values(h) {
			if !forwardedPrivate(v) {
				return false
			}
		}
	}
	return true
}

// forwardedPrivate checks every address in one forwarding header value, such
// as "203.0.113.7, 10.0.0.2" or `for="[2001:db8::1]:443";proto=https`.
func forwardedPrivate(v string) bool {
	for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' }) {
		part = strings.TrimSpace(part)
		if k, val, ok := strings.Cut(part, "="); ok {
			if !strings.EqualFold(strings.TrimSpace(k), "for") {
				continue
			}
			part = strings.Trim(strings.TrimSpace(val), `"`)
		}
		if host, _, err := net.SplitHostPort(part); err == nil {
			part = host
		}
		ip, err := netip.ParseAddr(strings.Trim(part, "[]"))
		if err != nil || !Addr(ip) {
			return false
		}
	}
	return true
}
