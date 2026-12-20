package app

import (
	"net"
	"net/netip"
	"net/url"
	"sort"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// virtualIfaces are interfaces no phone or browser reaches the server
// through: container and VM bridges.
var virtualIfaces = []string{"docker", "br-", "veth", "virbr", "cni", "flannel", "cali", "lxc", "vmnet", "utun"}

// Addresses lists where clients can reach this server: the configured public
// URL when it isn't localhost, then every LAN and VPN address of the
// interface it listens on (all of them for a wildcard address), then this
// computer.
func (c Config) Addresses() []spec.ServerAddress {
	_, port, err := net.SplitHostPort(c.Addr)
	if err != nil || port == "" {
		return nil
	}
	var out []spec.ServerAddress
	if u, err := url.Parse(c.PublicURL); err == nil && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" {
		out = append(out, spec.ServerAddress{Kind: "public", URL: strings.TrimRight(c.PublicURL, "/")})
	}
	host, _, _ := net.SplitHostPort(c.Addr)
	for _, ip := range listenIPs(host) {
		kind := "lan"
		if netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
			kind = "vpn"
		}
		out = append(out, spec.ServerAddress{Kind: kind, URL: "http://" + net.JoinHostPort(ip.String(), port)})
	}
	out = append(out, spec.ServerAddress{Kind: "this_computer", URL: "http://localhost:" + port})
	return dedupe(out)
}

// listenIPs are the private IPv4 addresses the server answers on.
func listenIPs(host string) []netip.Addr {
	if ip, err := netip.ParseAddr(host); err == nil && !ip.IsUnspecified() {
		if ip.Is4() && (ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip)) {
			return []netip.Addr{ip}
		}
		return nil
	}
	ifaces, _ := net.Interfaces()
	var out []netip.Addr
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || virtualIface(ifc.Name) {
			continue
		}
		out = append(out, ifaceIPs(ifc)...)
	}
	// LAN before VPN, so the first address is the one a phone on Wi-Fi wants.
	sort.SliceStable(out, func(i, j int) bool { return out[i].IsPrivate() && !out[j].IsPrivate() })
	return out
}

func virtualIface(name string) bool {
	for _, p := range virtualIfaces {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func dedupe(in []spec.ServerAddress) []spec.ServerAddress {
	seen := map[string]bool{}
	out := in[:0]
	for _, a := range in {
		if !seen[a.URL] {
			seen[a.URL] = true
			out = append(out, a)
		}
	}
	return out
}

// ifaceIPs are an interface's private and VPN IPv4 addresses.
func ifaceIPs(ifc net.Interface) []netip.Addr {
	addrs, _ := ifc.Addrs()
	var out []netip.Addr
	for _, a := range addrs {
		p, err := netip.ParsePrefix(a.String())
		if err != nil {
			continue
		}
		if ip := p.Addr().Unmap(); ip.Is4() && (ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip)) {
			out = append(out, ip)
		}
	}
	return out
}
