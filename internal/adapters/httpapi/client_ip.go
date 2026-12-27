package httpapi

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/privatesource"
)

// ClientIP is clientIP for the server's other handlers (the public pages).
func ClientIP(r *http.Request, trusted []netip.Prefix) string { return clientIP(r, trusted) }

// clientIP is the address a request came from, for rate limits and the
// security log. It is the connection's address unless that is one of
// trusted, the proxies the server sits behind (CADENZA_TRUSTED_PROXIES).
// Then it is the rightmost X-Forwarded-For address that is not itself a
// trusted proxy: everything left of it was written by the client and can be
// anything. With no trusted proxies the header is never read.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	remote := r.RemoteAddr
	if host, _, err := net.SplitHostPort(remote); err == nil {
		remote = host
	}
	addr, err := netip.ParseAddr(remote)
	if err != nil || !inAny(addr, trusted) {
		return remote
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return remote
		}
		if !inAny(hop, trusted) {
			return hop.Unmap().String()
		}
	}
	return remote
}

func inAny(addr netip.Addr, prefixes []netip.Prefix) bool {
	addr = addr.Unmap()
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// homeSource accepts a direct private peer, or one trusted proxy with
// exactly one private client. Never use clientIP's fallback to the proxy.
func homeSource(r *http.Request, trusted []netip.Prefix) bool {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !privatesource.Addr(peer.Addr()) {
		return false
	}
	proxy := inAny(peer.Addr(), trusted)
	if !homeHeaders(r.Header, proxy) {
		return false
	}
	if !proxy {
		return true
	}
	values := r.Header.Values("X-Forwarded-For")
	if len(values) != 1 {
		return false
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(values[0]))
	return err == nil && ip.Zone() == "" && privatesource.Addr(ip) && !inAny(ip, trusted)
}

func homeHeaders(headers http.Header, proxy bool) bool {
	for name := range headers {
		h := http.CanonicalHeaderKey(strings.ReplaceAll(name, "_", "-"))
		if proxy && name == "X-Forwarded-For" {
			continue
		}
		if strings.Contains(h, "Forwarded") || strings.HasSuffix(h, "-Ip") || strings.HasPrefix(h, "Cf-") ||
			strings.HasPrefix(h, "X-Envoy-") || strings.HasPrefix(h, "Cloudfront-") || h == "Via" || h == "X-Original-For" {
			return false
		}
	}
	return true
}
