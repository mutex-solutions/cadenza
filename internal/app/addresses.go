package app

import (
	"net"
	"net/netip"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery/mdns"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// virtualIfaces are interfaces no phone or browser reaches the server
// through: container and VM bridges.
var virtualIfaces = []string{"docker", "br-", "veth", "virbr", "cni", "flannel", "cali", "lxc", "vmnet", "utun"}

// Addresses returns the server's addresses and discovery status together so
// both reflect the same network interfaces, even after a network change.
func (c Config) Addresses() ([]spec.ServerAddress, *spec.Discovery) {
	host, port, err := net.SplitHostPort(c.Addr)
	if err != nil || port == "" {
		return nil, nil
	}
	return c.addressesFor(listenIPs(host), port, discoveryName())
}

func (c Config) addressesFor(ips []netip.Addr, port, computer string) ([]spec.ServerAddress, *spec.Discovery) {
	var out, vpn []spec.ServerAddress
	if u, err := url.Parse(c.PublicURL); err == nil && u.Hostname() != "" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" {
		out = append(out, spec.ServerAddress{Kind: "public", URL: strings.TrimRight(c.PublicURL, "/")})
	}
	hasLAN := false
	for _, ip := range ips {
		address := "http://" + net.JoinHostPort(ip.String(), port)
		if ip.IsPrivate() {
			hasLAN = true
			out = append(out, spec.ServerAddress{Kind: "lan", URL: address})
		} else {
			vpn = append(vpn, spec.ServerAddress{Kind: "vpn", URL: address})
		}
	}
	d := c.discoveryStatus(hasLAN, port)
	if name := mdns.HostName(computer); d.On && name != "" {
		out = append(out, spec.ServerAddress{Kind: "mdns", URL: "http://" + net.JoinHostPort(name+".local", port)})
	}
	out = append(out, vpn...)
	out = append(out, spec.ServerAddress{Kind: "this_computer", URL: "http://localhost:" + port})
	return dedupe(out), d
}

// listenIPs are the private IPv4 addresses the server answers on.
func listenIPs(host string) []netip.Addr {
	if strings.EqualFold(host, "localhost") {
		return nil
	}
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
