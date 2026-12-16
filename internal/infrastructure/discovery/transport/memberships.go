package transport

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"syscall"
)

// netInterface is one up, multicast-capable interface and its IPv4 addresses.
type netInterface struct {
	index    int
	prefixes []netip.Prefix
}

// memberships tracks which interfaces have joined the discovery group. The
// kernel keeps a membership per interface, not per address: joining again
// through a second or changed address on a joined interface fails with
// EADDRINUSE, so joins are keyed by interface index.
type memberships struct {
	list   func() ([]netInterface, error)
	join   func(iface [4]byte) error
	joined map[int]bool
	last   []netip.Prefix
}

// refresh joins the group on interfaces not yet joined and returns the IPv4
// addresses of every joined interface, sorted. An interface that disappears
// is forgotten, so it is joined again if it comes back. When the interfaces
// cannot be listed it keeps the previous answer for this tick rather than
// stopping announcements over a passing error.
func (m *memberships) refresh() []netip.Prefix {
	ifaces, err := m.list()
	if err != nil {
		return slices.Clone(m.last)
	}
	seen := make(map[int]bool, len(ifaces))
	var out []netip.Prefix
	for _, iface := range ifaces {
		if len(iface.prefixes) == 0 {
			continue
		}
		seen[iface.index] = true
		if !m.joined[iface.index] && !m.joinAny(iface) {
			continue
		}
		out = append(out, iface.prefixes...)
	}
	for index := range m.joined {
		if !seen[index] {
			delete(m.joined, index)
		}
	}
	slices.SortFunc(out, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })
	m.last = out
	return slices.Clone(out)
}

// joinAny joins through the first address that works; EADDRINUSE means the
// interface is already a member.
func (m *memberships) joinAny(iface netInterface) bool {
	for _, p := range iface.prefixes {
		err := m.join(p.Addr().As4())
		if err == nil || errors.Is(err, syscall.EADDRINUSE) {
			if m.joined == nil {
				m.joined = map[int]bool{}
			}
			m.joined[iface.index] = true
			return true
		}
	}
	return false
}

// multicastInterfaces lists every up, multicast-capable interface with its
// IPv4 addresses.
func multicastInterfaces() ([]netInterface, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("discovery: list interfaces: %w", err)
	}
	return interfaceAddrs(ifaces, func(i net.Interface) ([]net.Addr, error) { return i.Addrs() }), nil
}

// interfaceAddrs keeps the up multicast interfaces and their IPv4 addresses.
// An interface whose addresses cannot be read is skipped, not fatal, so one
// odd interface never hides the others.
func interfaceAddrs(ifaces []net.Interface, addrs func(net.Interface) ([]net.Addr, error)) []netInterface {
	var out []netInterface
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagMulticast == 0 {
			continue
		}
		list, err := addrs(iface)
		if err != nil {
			continue
		}
		ni := netInterface{index: iface.Index}
		for _, a := range list {
			if p, ok := ipv4Prefix(a); ok {
				ni.prefixes = append(ni.prefixes, p)
			}
		}
		out = append(out, ni)
	}
	return out
}
