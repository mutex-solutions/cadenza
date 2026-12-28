package mdns

import (
	"context"
	"net"
	"testing"
)

func TestTextCarriesWhatAnAppNeeds(t *testing.T) {
	txt := Service{Name: "vm2", Port: 20123, ID: "srv_1", Mode: "local", Version: "0.2.9"}.Text()
	if txt["cadenza"] != "1" || txt["id"] != "srv_1" || txt["name"] != "vm2" || txt["mode"] != "local" || txt["version"] != "0.2.9" {
		t.Fatalf("txt = %v", txt)
	}
	// Two servers on one computer get different instance names.
	a := Service{Name: "vm2", ID: "a1b2c3d4"}.Instance()
	b := Service{Name: "vm2", ID: "ffee0011"}.Instance()
	if a == b || a != "vm2-a1b2c3" {
		t.Fatalf("instances %q %q", a, b)
	}
}

func TestOnlyRealLANInterfacesAdvertise(t *testing.T) {
	for _, n := range []string{"docker0", "br-1a2b", "veth9", "tailscale0", "lo", "wg0"} {
		if !isVirtual(n) {
			t.Errorf("%s should be skipped", n)
		}
	}
	for _, n := range []string{"eth0", "en0", "wlan0", "enp3s0"} {
		if isVirtual(n) {
			t.Errorf("%s should advertise", n)
		}
	}
	priv := []net.Addr{&net.IPNet{IP: net.ParseIP("192.168.100.102"), Mask: net.CIDRMask(24, 32)}}
	pub := []net.Addr{&net.IPNet{IP: net.ParseIP("8.8.8.8"), Mask: net.CIDRMask(24, 32)}}
	if !hasPrivateV4(priv) || hasPrivateV4(pub) {
		t.Fatal("only private IPv4 addresses count")
	}
}

func TestHostNameIsTheFirstLabelAsAHostName(t *testing.T) {
	for in, want := range map[string]string{
		"vm2": "vm2", "VM2.lan": "vm2", "Long's MacBook Pro.local": "longs-macbook-pro",
		"-x_y-": "x-y", "  ": "", "Ünï": "n",
	} {
		if got := HostName(in); got != want {
			t.Errorf("HostName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAdvertiseNeedsLANInterfaces(t *testing.T) {
	for _, names := range [][]string{nil, {}, {"eth0"}} {
		called := false
		err := advertise(t.Context(), Service{}, names, func(context.Context, Service, []string) error { called = true; return nil })
		if err != nil || called != (len(names) > 0) {
			t.Errorf("%v: responder called = %v, err = %v", names, called, err)
		}
	}
}
