package discovery

import (
	"net/netip"
	"testing"
)

func prefix(addr string, bits int) netip.Prefix {
	return netip.PrefixFrom(netip.MustParseAddr(addr), bits)
}

func TestTargetsFor(t *testing.T) {
	lan := []netip.Prefix{prefix("10.0.0.5", 24), prefix("192.168.1.7", 24), prefix("203.0.113.5", 24), prefix("127.0.0.1", 8)}
	cases := []struct {
		name   string
		addr   string
		ifaces []netip.Prefix
		allow  bool
		urls   []string
		fail   bool
	}{
		{name: "wildcard picks each private address", addr: ":8080", ifaces: lan, urls: []string{"http://10.0.0.5:8080", "http://192.168.1.7:8080"}},
		{name: "wildcard skips link-local and CGNAT", addr: ":8080", ifaces: []netip.Prefix{prefix("169.254.1.5", 16), prefix("100.64.0.7", 10), prefix("172.16.0.9", 12)}, urls: []string{"http://172.16.0.9:8080"}},
		{name: "specific CGNAT ip skips", addr: "100.64.0.7:8080", ifaces: []netip.Prefix{prefix("100.64.0.7", 10)}},
		{name: "specific link-local ip skips", addr: "169.254.1.5:8080", ifaces: []netip.Prefix{prefix("169.254.1.5", 16)}},
		{name: "zero host is wildcard", addr: "0.0.0.0:9000", ifaces: lan, urls: []string{"http://10.0.0.5:9000", "http://192.168.1.7:9000"}},
		{name: "ipv6 zero host is wildcard", addr: "[::]:9000", ifaces: lan, urls: []string{"http://10.0.0.5:9000", "http://192.168.1.7:9000"}},
		{name: "loopback listen skips", addr: "127.0.0.1:8080", ifaces: lan},
		{name: "localhost listen skips", addr: "localhost:8080", ifaces: lan},
		{name: "forced loopback", addr: "127.0.0.1:8080", ifaces: lan, allow: true, urls: []string{"http://127.0.0.1:8080"}},
		{name: "forced localhost", addr: "localhost:8080", ifaces: lan, allow: true, urls: []string{"http://127.0.0.1:8080"}},
		{name: "specific LAN ip", addr: "192.168.1.7:8080", ifaces: lan, urls: []string{"http://192.168.1.7:8080"}},
		{name: "specific LAN ip without matching interface", addr: "192.168.1.7:8080", ifaces: []netip.Prefix{prefix("10.0.0.5", 24)}, urls: []string{"http://192.168.1.7:8080"}},
		{name: "specific public ip skips", addr: "203.0.113.5:8080", ifaces: lan},
		{name: "no LAN interfaces", addr: ":8080", ifaces: []netip.Prefix{prefix("127.0.0.1", 8)}},
		{name: "malformed address", addr: "8080", fail: true},
		{name: "missing port", addr: ":", fail: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := targetsFor(c.addr, c.ifaces, c.allow)
			if (err != nil) != c.fail {
				t.Fatalf("error = %v, want fail=%v", err, c.fail)
			}
			if len(got) != len(c.urls) {
				t.Fatalf("targets = %+v, want %d with urls %v", got, len(c.urls), c.urls)
			}
			for i, want := range c.urls {
				if got[i].url != want {
					t.Errorf("target %d url = %q, want %q", i, got[i].url, want)
				}
			}
		})
	}
}

func TestTargetsUseMatchingInterface(t *testing.T) {
	got, err := targetsFor("192.168.1.7:8080", []netip.Prefix{prefix("10.0.0.5", 24), prefix("192.168.1.7", 24)}, false)
	if err != nil || len(got) != 1 {
		t.Fatalf("targets = %+v, err %v", got, err)
	}
	if got[0].iface != netip.MustParseAddr("192.168.1.7") {
		t.Fatalf("sent through %s, want the interface holding the address", got[0].iface)
	}
}

func TestIsLoopbackListen(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:8080": true, "localhost:8080": true, "[::1]:8080": true,
		":8080": false, "0.0.0.0:8080": false, "192.168.1.5:8080": false, "bad": false,
	} {
		if got := isLoopbackListen(addr); got != want {
			t.Errorf("isLoopbackListen(%q) = %v, want %v", addr, got, want)
		}
	}
}
