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

// Client names the address a request started from: the first address in the
// forwarding headers when a proxy added them, otherwise the peer. It is only
// meaningful when Request reports a private origin, and is used to tell
// machines on the same network apart, not to authorize anything.
func Client(r *http.Request) netip.Addr {
	for _, h := range forwardHeaders {
		for _, v := range r.Header.Values(h) {
			if ip, ok := firstForwarded(v); ok {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return ip.Unmap()
}

// firstForwarded returns the first address in one forwarding header value.
func firstForwarded(v string) (netip.Addr, bool) {
	for _, part := range forwardedParts(v) {
		if ip, err := netip.ParseAddr(part); err == nil {
			return ip.Unmap(), true
		}
	}
	return netip.Addr{}, false
}

// forwardedPrivate checks every address in one forwarding header value,
// such as "203.0.113.7, 10.0.0.2" or `for="[2001:db8::1]:443";proto=https`.
func forwardedPrivate(v string) bool {
	for _, part := range forwardedParts(v) {
		ip, err := netip.ParseAddr(part)
		if err != nil || !Addr(ip) {
			return false
		}
	}
	return true
}

// forwardedParts splits one forwarding header value into bare address
// strings, keeping only the "for" element of a Forwarded header.
func forwardedParts(v string) []string {
	var out []string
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
		out = append(out, strings.Trim(part, "[]"))
	}
	return out
}
