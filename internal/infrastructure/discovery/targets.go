package discovery

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
)

// announceTarget is one local interface and the URL peers on it reach the
// server at.
type announceTarget struct {
	iface  netip.Addr
	prefix netip.Prefix
	url    string
}

// IsLoopbackListen reports whether addr listens only on loopback.
func IsLoopbackListen(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

// targetsFor turns the server's listen address and local interfaces into the
// LAN URLs it can announce. The configured CADENZA_PUBLIC_URL is deliberately
// not used: behind a reverse proxy it names the public host, not the address
// neighbours reach this server at.
func targetsFor(addr string, ifaces []netip.Prefix, allowLoopback bool) ([]announceTarget, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return nil, fmt.Errorf("discovery: listen address %q must be host:port", addr)
	}
	if host == "" {
		return wildcardTargets(port, ifaces, allowLoopback), nil
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		if strings.EqualFold(host, "localhost") {
			if !allowLoopback {
				return nil, nil
			}
			return loopbackTargets(port, ifaces), nil
		}
		return nil, nil
	}
	ip = ip.Unmap()
	if ip.IsUnspecified() {
		return wildcardTargets(port, ifaces, allowLoopback), nil
	}
	if ip.IsLoopback() {
		if !allowLoopback {
			return nil, nil
		}
		return loopbackTargets(port, ifaces), nil
	}
	if !isLANAddr(ip) {
		return nil, nil
	}
	return specificTargets(ip, port, ifaces), nil
}

// isLANAddr reports whether ip is a private (RFC 1918) IPv4 address. Public,
// carrier-grade NAT (100.64.0.0/10) and link-local addresses are never
// announced: the phone would drop them, or they would name another network.
func isLANAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.Is4() && ip.IsPrivate()
}

func wildcardTargets(port string, ifaces []netip.Prefix, allowLoopback bool) []announceTarget {
	var out []announceTarget
	for _, p := range ifaces {
		ip := p.Addr().Unmap()
		if !ip.Is4() || ip.IsUnspecified() {
			continue
		}
		if ip.IsLoopback() {
			if !allowLoopback {
				continue
			}
		} else if !isLANAddr(ip) {
			continue
		}
		out = append(out, announceTarget{iface: ip, prefix: p, url: urlFor(ip, port)})
	}
	return out
}

func loopbackTargets(port string, ifaces []netip.Prefix) []announceTarget {
	var out []announceTarget
	for _, p := range ifaces {
		ip := p.Addr().Unmap()
		if ip.Is4() && ip.IsLoopback() {
			out = append(out, announceTarget{iface: ip, prefix: p, url: urlFor(ip, port)})
		}
	}
	return out
}

// specificTargets uses a specific non-loopback listen IP in the URL, sent on
// the interface that carries it (or every LAN interface when none matches).
func specificTargets(ip netip.Addr, port string, ifaces []netip.Prefix) []announceTarget {
	url := urlFor(ip, port)
	var send []netip.Prefix
	for _, p := range ifaces {
		addr := p.Addr().Unmap()
		if addr.Is4() && isLANAddr(addr) && p.Contains(ip) {
			send = append(send, p)
		}
	}
	if len(send) == 0 {
		for _, p := range ifaces {
			if addr := p.Addr().Unmap(); addr.Is4() && isLANAddr(addr) {
				send = append(send, p)
			}
		}
	}
	out := make([]announceTarget, 0, len(send))
	for _, p := range send {
		out = append(out, announceTarget{iface: p.Addr().Unmap(), prefix: p, url: url})
	}
	return out
}

func urlFor(ip netip.Addr, port string) string {
	return "http://" + net.JoinHostPort(ip.String(), port)
}
