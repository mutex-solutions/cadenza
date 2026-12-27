package app

import (
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery/mdns"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// virtualIfaces are interfaces no phone or browser reaches the server
// through: container and VM bridges.
var virtualIfaces = []string{"docker", "br-", "veth", "virbr", "cni", "flannel", "cali", "lxc", "vmnet"}

var (
	tailnet4 = netip.MustParsePrefix("100.64.0.0/10")
	tailnet6 = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
)

func tailnetIP(ip netip.Addr) bool { return tailnet4.Contains(ip) || tailnet6.Contains(ip) }

// Addresses returns the server's addresses and discovery status together so
// both reflect the same network interfaces, even after a network change.
// used is the address the asking client reached the server at, or "": a
// private one is listed too, since a server behind a container's published
// port learns its real address no other way.
func (c Config) Addresses(used string) ([]spec.ServerAddress, *spec.Discovery) {
	return c.addresses(used, listenIPs)
}

func (c Config) addresses(used string, scan func(string) []netip.Addr) ([]spec.ServerAddress, *spec.Discovery) {
	host, port, err := net.SplitHostPort(c.Addr)
	if err != nil || port == "" {
		return nil, nil
	}
	return c.addressesFor(scan(host), port, discoveryName(), used)
}

// Version checks share a scan of this listener, never the address a client used.
func (c Config) versionAddresses(scan func(string) []netip.Addr, now func() time.Time) func(string) ([]spec.ServerAddress, *spec.Discovery) {
	var mu sync.Mutex
	var ips []netip.Addr
	var until time.Time
	cached := func(host string) []netip.Addr {
		mu.Lock()
		defer mu.Unlock()
		if t := now(); !t.Before(until) {
			ips = scan(host)
			until = t.Add(5 * time.Second)
		}
		return ips
	}
	return func(used string) ([]spec.ServerAddress, *spec.Discovery) {
		return c.addresses(used, cached)
	}
}

func (c Config) addressesFor(ips []netip.Addr, port, computer, used string) ([]spec.ServerAddress, *spec.Discovery) {
	var out, vpn []spec.ServerAddress
	if u, err := url.Parse(c.PublicURL); err == nil && u.Hostname() != "" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" {
		out = append(out, spec.ServerAddress{Kind: publicKind(u.Hostname()), URL: strings.TrimRight(c.PublicURL, "/")})
	}
	hasLAN := false
	listed := ips
	if !c.ownInterfaces() {
		listed = nil
	}
	for _, ip := range listed {
		address := "http://" + net.JoinHostPort(ip.String(), port)
		if !tailnetIP(ip) {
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
	if a, ok := c.usedAddress(used, ips); ok {
		out = append(out, a)
	}
	if here := c.thisComputer(port); here != "" {
		out = append(out, spec.ServerAddress{Kind: "this_computer", URL: here})
	}
	if d.Reason == containerReason && !slices.ContainsFunc(out, func(a spec.ServerAddress) bool { return a.Kind != "this_computer" }) {
		d.Reason = containerNoAddressReason
	}
	return dedupe(out), d
}

// ownInterfaces reports whether phones and browsers reach the server on its
// own network interfaces. In a container they don't: those are the
// container's, behind a published port, unless CADENZA_DISCOVERY=on says
// the container shares the host's network.
func (c Config) ownInterfaces() bool { return !c.container || (c.discoverySet && c.Discovery) }

// publicKind labels CADENZA_PUBLIC_URL: an address on a home network or VPN
// is not "public".
func publicKind(host string) string {
	ip, err := netip.ParseAddr(host)
	switch {
	case strings.HasSuffix(strings.ToLower(host), ".ts.net"), err == nil && tailnetIP(ip.Unmap()):
		return "vpn"
	case err == nil && ip.Unmap().IsPrivate():
		return "lan"
	}
	return "public"
}

// usedAddress lists the address a client reached the server at when it is a
// private one other clients can use too: not localhost, and not a
// container's own address, which only its host reaches.
func (c Config) usedAddress(used string, ips []netip.Addr) (spec.ServerAddress, bool) {
	u, err := url.Parse(used)
	host := ""
	if err == nil {
		host = strings.ToLower(u.Hostname())
	}
	if host == "" || (u.Scheme != "http" && u.Scheme != "https") || !privateHost(host) {
		return spec.ServerAddress{}, false
	}
	a := spec.ServerAddress{Kind: "lan", URL: u.Scheme + "://" + u.Host}
	if ip, err := netip.ParseAddr(host); err == nil {
		a.Kind = publicKind(host)
		return a, a.Kind != "public" && (c.ownInterfaces() || !slices.Contains(ips, ip.Unmap()))
	}
	switch {
	case host == "localhost" || strings.HasSuffix(host, ".localhost"):
		return spec.ServerAddress{}, false
	case strings.HasSuffix(host, ".ts.net"):
		a.Kind = "vpn"
	case strings.HasSuffix(host, ".local"):
		a.Kind = "mdns"
	}
	return a, true
}

// thisComputer is the address a browser on the server's own computer opens.
// For a container that is the published port, which only an http
// CADENZA_PUBLIC_URL with a port tells.
func (c Config) thisComputer(port string) string {
	if c.ownInterfaces() {
		return "http://" + net.JoinHostPort(orLocalhost(c.onlyHost()), port)
	}
	u, err := url.Parse(c.PublicURL)
	if err != nil || c.autoURL || u.Scheme != "http" || u.Port() == "" {
		return ""
	}
	return "http://localhost:" + u.Port()
}

// onlyHost is the one address CADENZA_ADDR makes the server listen on, or ""
// when localhost answers too.
func (c Config) onlyHost() string {
	host, _, err := net.SplitHostPort(c.Addr)
	if err != nil || host == "" || strings.EqualFold(host, "localhost") {
		return ""
	}
	if ip, err := netip.ParseAddr(host); err == nil && (ip.IsUnspecified() || ip.IsLoopback()) {
		return ""
	}
	return host
}

func orLocalhost(host string) string {
	if host == "" {
		return "localhost"
	}
	return host
}

// listenIPs are the LAN and VPN addresses the server answers on.
func listenIPs(host string) []netip.Addr {
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip, err := netip.ParseAddr(host); err == nil && !ip.IsUnspecified() {
		if ip.Is4() && ip.IsPrivate() || tailnetIP(ip) {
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
		addrs, _ := ifc.Addrs()
		out = append(out, ifaceIPs(ifc.Name, addrs)...)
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

// macOS uses utun for many VPNs. Only list its Tailscale ranges, never
// a corporate tunnel's private address as a Wi-Fi pairing option.
func ifaceIPs(name string, addrs []net.Addr) []netip.Addr {
	var out, v6 []netip.Addr
	tunnel := strings.HasPrefix(name, "utun")
	for _, a := range addrs {
		p, err := netip.ParsePrefix(a.String())
		if err != nil {
			continue
		}
		ip := p.Addr().Unmap()
		switch {
		case tailnet4.Contains(ip), !tunnel && ip.Is4() && ip.IsPrivate():
			out = append(out, ip)
		case tailnet6.Contains(ip):
			v6 = append(v6, ip)
		}
	}
	return append(out, v6...)
}
