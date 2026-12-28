package mdns

import (
	"context"
	"net"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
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

// A server started before its network has an address advertises once it has
// one, only there, and not before.
func TestAdvertiseWaitsForALANInterface(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var up atomic.Bool
		look := func() []string {
			if up.Load() {
				return []string{"eth0"}
			}
			return nil
		}
		on := make(chan []string, 1)
		ended := make(chan error, 1)
		go func() {
			ended <- advertise(ctx, Service{}, 10*time.Second, look, func(ctx context.Context, _ Service, ifaces []string) error {
				on <- ifaces
				<-ctx.Done()
				return nil
			})
		}()
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(on) != 0 || len(ended) != 0 {
			t.Fatalf("with no interface: advertises %t, ended %t", len(on) != 0, len(ended) != 0)
		}
		up.Store(true)
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if len(on) != 1 {
			t.Fatal("does not advertise once there is an interface")
		}
		if got := <-on; !slices.Equal(got, []string{"eth0"}) {
			t.Fatalf("advertises on %v", got)
		}
		cancel()
		if err := <-ended; err != nil {
			t.Fatal(err)
		}
	})
}

func TestAdvertiseStopsWhileItWaits(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	none := func() []string { return nil }
	err := advertise(ctx, Service{}, time.Hour, none, func(context.Context, Service, []string) error {
		t.Error("the responder ran with no interface")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
