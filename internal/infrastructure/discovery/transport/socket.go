package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"syscall"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery"
)

// Listen opens the shared discovery port and joins the multicast group on
// every up multicast IPv4 interface.
func Listen(ctx context.Context) (discovery.Transport, error) {
	lc := net.ListenConfig{Control: reuseControl}
	pc, err := lc.ListenPacket(ctx, "udp4", "0.0.0.0:"+strconv.Itoa(discovery.Port))
	if err != nil {
		return nil, fmt.Errorf("discovery: listen on udp %d: %w", discovery.Port, err)
	}
	conn, ok := pc.(*net.UDPConn)
	if !ok {
		return nil, errors.Join(errors.New("discovery: listener is not a UDP socket"), pc.Close())
	}
	t := &udpTransport{conn: conn, joined: map[netip.Addr]bool{}}
	if err := t.configure(); err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return t, nil
}

// reuseControl lets several processes on this host share the discovery port.
func reuseControl(_, _ string, c syscall.RawConn) error {
	var sockErr error
	if err := c.Control(func(fd uintptr) { sockErr = setReuse(fd) }); err != nil {
		return err
	}
	return sockErr
}

// udpTransport is the real IPv4 multicast socket.
type udpTransport struct {
	conn   *net.UDPConn
	mu     sync.Mutex
	ifaces []netip.Prefix
	joined map[netip.Addr]bool
	sendMu sync.Mutex
}

var multicastAddr = netip.AddrPortFrom(netip.MustParseAddr(discovery.Group), discovery.Port)

// configure sets the link-local TTL, keeps multicast loopback on for local
// apps, and joins the group on every multicast-capable IPv4 interface that is
// up right now. With no network yet the socket stays open; refresh on each
// Interfaces call joins interfaces as they appear.
func (t *udpTransport) configure() error {
	if err := t.control(func(fd uintptr) error {
		if err := setMulticastTTL(fd, discovery.TTL); err != nil {
			return err
		}
		return setMulticastLoopback(fd, true)
	}); err != nil {
		return fmt.Errorf("discovery: set multicast options: %w", err)
	}
	t.refresh()
	return nil
}

// refresh lists the current up multicast IPv4 interfaces, joins any new ones,
// and replaces the cached list so DHCP and late-starting networks are picked
// up without restarting the server.
func (t *udpTransport) refresh() {
	ifaces, err := multicastInterfaces()
	if err != nil {
		return
	}
	group := netip.MustParseAddr(discovery.Group).As4()
	t.mu.Lock()
	defer t.mu.Unlock()
	current := make([]netip.Prefix, 0, len(ifaces))
	for _, p := range ifaces {
		ip := p.Addr().Unmap()
		if !ip.Is4() {
			continue
		}
		if !t.joined[ip] {
			err := t.control(func(fd uintptr) error { return joinMulticastGroup(fd, group, ip.As4()) })
			if err != nil {
				continue
			}
			if t.joined == nil {
				t.joined = map[netip.Addr]bool{}
			}
			t.joined[ip] = true
		}
		current = append(current, p)
	}
	slices.SortFunc(current, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })
	t.ifaces = current
}

func (t *udpTransport) control(fn func(fd uintptr) error) error {
	raw, err := t.conn.SyscallConn()
	if err != nil {
		return err
	}
	var opErr error
	if err := raw.Control(func(fd uintptr) { opErr = fn(fd) }); err != nil {
		return err
	}
	return opErr
}

// multicastInterfaces lists every up, multicast-capable IPv4 interface.
func multicastInterfaces() ([]netip.Prefix, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("discovery: list interfaces: %w", err)
	}
	var out []netip.Prefix
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return nil, fmt.Errorf("discovery: addresses of %s: %w", iface.Name, err)
		}
		for _, a := range addrs {
			if p, ok := ipv4Prefix(a); ok {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

func ipv4Prefix(a net.Addr) (netip.Prefix, bool) {
	switch v := a.(type) {
	case *net.IPNet:
		ip, ok := v4Addr(v.IP)
		if !ok {
			return netip.Prefix{}, false
		}
		ones, bits := v.Mask.Size()
		if bits != 32 {
			return netip.Prefix{}, false
		}
		return netip.PrefixFrom(ip, ones), true
	case *net.IPAddr:
		ip, ok := v4Addr(v.IP)
		if !ok {
			return netip.Prefix{}, false
		}
		return netip.PrefixFrom(ip, 32), true
	}
	return netip.Prefix{}, false
}

func v4Addr(ip net.IP) (netip.Addr, bool) {
	v4 := ip.To4()
	if v4 == nil {
		return netip.Addr{}, false
	}
	addr, ok := netip.AddrFromSlice(v4)
	return addr.Unmap(), ok
}

// Interfaces refreshes the multicast memberships and returns a copy of the
// current interfaces the socket joined.
func (t *udpTransport) Interfaces() []netip.Prefix {
	t.refresh()
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.ifaces)
}

// SendMulticast sends data to the group through iface.
func (t *udpTransport) SendMulticast(data []byte, iface netip.Addr) error {
	ip := iface.Unmap()
	if !ip.Is4() {
		return fmt.Errorf("discovery: multicast interface %s is not IPv4", iface)
	}
	t.sendMu.Lock()
	defer t.sendMu.Unlock()
	if err := t.control(func(fd uintptr) error { return setMulticastInterface(fd, ip.As4()) }); err != nil {
		return fmt.Errorf("discovery: set multicast interface %s: %w", iface, err)
	}
	if _, err := t.conn.WriteToUDPAddrPort(data, multicastAddr); err != nil {
		return fmt.Errorf("discovery: send multicast: %w", err)
	}
	return nil
}

// SendUnicast sends data to one address.
func (t *udpTransport) SendUnicast(data []byte, to netip.AddrPort) error {
	if _, err := t.conn.WriteToUDPAddrPort(data, to); err != nil {
		return fmt.Errorf("discovery: send to %s: %w", to, err)
	}
	return nil
}

// Receive waits for one datagram.
func (t *udpTransport) Receive() (discovery.Packet, error) {
	buf := make([]byte, discovery.MaxDatagram+1)
	n, from, err := t.conn.ReadFromUDPAddrPort(buf)
	if err != nil {
		return discovery.Packet{}, err
	}
	data := make([]byte, n)
	copy(data, buf[:n])
	return discovery.Packet{Data: data, From: from}, nil
}

// Close closes the socket.
func (t *udpTransport) Close() error { return t.conn.Close() }
