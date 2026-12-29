// Package mdns advertises the server as _cadenza._tcp over multicast DNS
// (DNS-SD), so phones find it with the system's own service browser: Android's
// NsdManager and iOS's NWBrowser, which needs no multicast entitlement. It
// runs beside the UDP announcer; either is enough for an app to find the
// server.
package mdns

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/brutella/dnssd"
)

// ServiceType is the DNS-SD type the apps browse for.
const ServiceType = "_cadenza._tcp"

// Service is what the server advertises.
type Service struct {
	Name    string // shown to people nearby, usually the host name
	Port    int
	ID      string
	Mode    string // local or public
	Version string
}

// Text is the TXT record: what an app needs before it connects.
func (s Service) Text() map[string]string {
	return map[string]string{"cadenza": "1", "id": s.ID, "name": s.Name, "mode": s.Mode, "version": s.Version}
}

// Instance is the DNS-SD instance name: the server's name and the start of
// its id, so two servers on one computer don't collide. The apps show the
// TXT name.
func (s Service) Instance() string {
	id := s.ID
	if len(id) > 6 {
		id = id[:6]
	}
	if id == "" {
		return s.Name
	}
	return s.Name + "-" + id
}

// Responder runs until ctx ends; tests replace it.
type Responder func(ctx context.Context, s Service, ifaces []string) error

// Advertise runs the real responder only on the LAN interfaces. While there
// are none, as on a computer still starting its network, it looks again every
// interval.
func Advertise(ctx context.Context, s Service, every time.Duration) error {
	return advertise(ctx, s, every, LANInterfaces, respond)
}

func advertise(ctx context.Context, s Service, every time.Duration, lan func() []string, run Responder) error {
	ifaces := waitForLAN(ctx, every, lan)
	if len(ifaces) == 0 {
		return nil // dnssd treats an empty list as all interfaces
	}
	return run(ctx, s, ifaces)
}

// waitForLAN is lan's first answer that isn't empty, or nil when ctx ends.
func waitForLAN(ctx context.Context, every time.Duration, lan func() []string) []string {
	if ifaces := lan(); len(ifaces) > 0 {
		return ifaces
	}
	again := time.NewTicker(every)
	defer again.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-again.C:
			if ifaces := lan(); len(ifaces) > 0 {
				return ifaces
			}
		}
	}
}

func respond(ctx context.Context, s Service, ifaces []string) error {
	sv, err := dnssd.NewService(dnssd.Config{Name: s.Instance(), Type: ServiceType, Domain: "local", Host: HostName(s.Name),
		Port: s.Port, Text: s.Text(), Ifaces: ifaces})
	if err != nil {
		return err
	}
	rp, err := dnssd.NewResponder()
	if err != nil {
		return err
	}
	if _, err := rp.Add(sv); err != nil {
		return err
	}
	return rp.Respond(ctx)
}

// virtual names interfaces that are not the local network people's phones
// are on: containers, bridges, VPNs.
var virtual = []string{"docker", "br-", "veth", "virbr", "vmnet", "tailscale", "tun", "tap", "wg", "zt", "cni", "flannel", "cali", "lo"}

// LANInterfaces are the interfaces with a private IPv4 address that phones on
// the same Wi-Fi can reach.
func LANInterfaces() []string {
	list, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, i := range list {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagMulticast == 0 || isVirtual(i.Name) {
			continue
		}
		addrs, _ := i.Addrs()
		if hasPrivateV4(addrs) {
			out = append(out, i.Name)
		}
	}
	return out
}

func isVirtual(name string) bool {
	for _, p := range virtual {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// HostName is the name the responder answers for, without ".local": the
// first label of the computer's name in lower case, with only letters,
// digits and hyphens. Empty when nothing usable is left; dnssd then picks.
func HostName(computer string) string {
	label, _, _ := strings.Cut(strings.TrimSpace(computer), ".")
	var b strings.Builder
	for _, r := range strings.ToLower(label) {
		if b.Len() == 63 { // DNS label limit
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == ' ' || r == '_':
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func hasPrivateV4(addrs []net.Addr) bool {
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if ok && ip.Unmap().Is4() && ip.Unmap().IsPrivate() {
			return true
		}
	}
	return false
}
