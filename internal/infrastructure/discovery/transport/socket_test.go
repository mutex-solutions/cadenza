package transport

import (
	"net"
	"net/netip"
	"testing"
)

func TestIPv4Prefix(t *testing.T) {
	cases := []struct {
		name string
		addr net.Addr
		want netip.Prefix
		ok   bool
	}{
		{"ipv4 network", &net.IPNet{IP: net.ParseIP("192.168.1.5"), Mask: net.CIDRMask(24, 32)}, prefix("192.168.1.5", 24), true},
		{"ipv4 host", &net.IPAddr{IP: net.ParseIP("10.0.0.7")}, prefix("10.0.0.7", 32), true},
		{"ipv4 mapped network", &net.IPNet{IP: net.ParseIP("::ffff:192.168.1.5"), Mask: net.CIDRMask(24, 32)}, prefix("192.168.1.5", 24), true},
		{"ipv6 network", &net.IPNet{IP: net.ParseIP("fd00::1"), Mask: net.CIDRMask(64, 128)}, netip.Prefix{}, false},
		{"ipv6 host", &net.IPAddr{IP: net.ParseIP("fe80::1")}, netip.Prefix{}, false},
		{"unix address", &net.UnixAddr{Name: "/tmp/x"}, netip.Prefix{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := ipv4Prefix(c.addr)
			if ok != c.ok || (ok && got != c.want) {
				t.Fatalf("ipv4Prefix = %v, %v; want %v, %v", got, ok, c.want, c.ok)
			}
		})
	}
}

func prefix(addr string, bits int) netip.Prefix {
	return netip.PrefixFrom(netip.MustParseAddr(addr), bits)
}
