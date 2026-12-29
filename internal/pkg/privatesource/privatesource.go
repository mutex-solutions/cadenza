package privatesource

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// tailscale is Tailscale's address range (carrier-grade NAT space).
var tailscale = netip.MustParsePrefix("100.64.0.0/10")

// Forwarding reports whether a proxy adds the header name to what it passes
// on. It is the one list of these headers: every check for private addresses
// asks it.
func Forwarding(name string) bool {
	h := canonical(name)
	return strings.Contains(h, "Forwarded") || strings.HasSuffix(h, "-Ip") || strings.HasPrefix(h, "Cf-") ||
		strings.HasPrefix(h, "X-Envoy-") || strings.HasPrefix(h, "Cloudfront-") || h == "Via" || h == "X-Original-For"
}

// namesClient reports whether the header is a forwarding one whose value is
// the address of who is in front of the proxy. The others say how the request
// came, such as X-Forwarded-Proto.
func namesClient(name string) bool {
	h := canonical(name)
	if !Forwarding(h) {
		return false
	}
	for _, end := range []string{"-For", "-Ip", "-Ipv6", "-Address"} {
		if strings.HasSuffix(h, end) {
			return true
		}
	}
	return h == "Forwarded"
}

// canonical writes a header's name one way: some servers take _ for -.
func canonical(name string) string {
	return http.CanonicalHeaderKey(strings.ReplaceAll(name, "_", "-"))
}

// Addr reports whether ip is reachable only from this computer or a private
// network.
func Addr(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || tailscale.Contains(ip)
}

// maxForwarded is the most bytes of forwarding headers read for one request:
// a hundred proxies. With more it does not count as private.
const maxForwarded = 8 << 10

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
	read := 0
	for name, values := range r.Header {
		if !namesClient(name) {
			continue
		}
		for _, v := range values {
			if read += len(v); read > maxForwarded || !forwardedPrivate(v) {
				return false
			}
		}
	}
	return true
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
