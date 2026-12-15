package safedial

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrNotPublic is a refused connection to an address that is not on the
// public internet.
var ErrNotPublic = errors.New("the address is not on the public internet")

// notPublic are the ranges netip has no predicate for that still must not
// be reached: shared address space, IETF and benchmarking blocks, the
// reserved range, NAT64 (which can wrap a private IPv4 address), 6to4 and
// the documentation ranges.
var notPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

// PublicAddr reports whether ip is a public unicast address.
func PublicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() ||
		ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// Options change what a client may reach.
type Options struct {
	// Timeout bounds one request; 0 means 30 seconds.
	Timeout time.Duration
	// AllowLoopback also accepts this computer's own addresses. Only for
	// tests and trials with every server on one machine, never in production.
	AllowLoopback bool
}

// control returns a net.Dialer Control function. It runs after DNS, on the
// address actually dialled, so a name that resolves to a public address
// once and a private one later (DNS rebinding) is still refused.
func control(allowLoopback bool) func(_, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("%w: %q", ErrNotPublic, address)
		}
		if ip := ap.Addr().Unmap(); PublicAddr(ip) || (allowLoopback && ip.IsLoopback()) {
			return nil
		}
		return fmt.Errorf("%w: %s", ErrNotPublic, ap.Addr())
	}
}

// Client is an HTTP client that dials only public addresses, uses no proxy
// (the proxy's address would be checked instead of the target's) and
// follows no redirects (a public address could send it to a private one).
func Client(o Options) *http.Client {
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Second
	}
	d := &net.Dialer{Timeout: 10 * time.Second, Control: control(o.AllowLoopback)}
	return &http.Client{
		Timeout: o.Timeout,
		Transport: &http.Transport{
			DialContext:         d.DialContext,
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConns:        20,
			IdleConnTimeout:     90 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
