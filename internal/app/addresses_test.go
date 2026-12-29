// Addresses, discovery status and QR codes must agree about the listener.

package app

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func TestVersionSharesOnlyTheInterfaceScan(t *testing.T) {
	c := Config{Addr: ":20123", Mode: spec.ModeLocal, Discovery: true}
	now := time.Unix(100, 0)
	var scans atomic.Int32
	lookup := c.versionAddresses(func(string) []netip.Addr {
		scans.Add(1)
		if now.Unix() == 100 {
			return []netip.Addr{netip.MustParseAddr("192.168.1.2")}
		}
		return nil
	}, func() time.Time { return now })
	var wg sync.WaitGroup
	for range 8 {
		for _, used := range []string{"http://10.0.0.1:80", "http://10.0.0.2:80"} {
			wg.Go(func() {
				list, d := lookup(used)
				other := slices.ContainsFunc(list, func(a spec.ServerAddress) bool {
					return strings.HasPrefix(a.URL, "http://10.") && a.URL != used
				})
				if !d.On || !slices.Contains(list, spec.ServerAddress{Kind: "lan", URL: used}) || other {
					t.Errorf("addresses for %s: %v, discovery: %+v", used, list, d)
				}
			})
		}
	}
	wg.Wait()
	if n := scans.Load(); n != 1 {
		t.Errorf("16 version checks made %d interface scans, want 1", n)
	}
	now = now.Add(5 * time.Second)
	list, d := lookup("")
	if scans.Load() != 2 || d.On || len(list) != 1 || list[0].Kind != "this_computer" {
		t.Errorf("network change: %v, discovery: %+v, scans: %d", list, d, scans.Load())
	}
}

func TestTunnelAddresses(t *testing.T) {
	var addrs []net.Addr
	for _, ip := range []string{"10.10.10.1", "100.63.255.255", "100.128.0.1", "fd00::1", "fd7a:115c:a1e0::1", "100.64.0.7"} {
		addr := netip.MustParseAddr(ip)
		addrs = append(addrs, &net.IPNet{IP: net.ParseIP(ip), Mask: net.CIDRMask(addr.BitLen(), addr.BitLen())})
	}
	want := []netip.Addr{netip.MustParseAddr("100.64.0.7"), netip.MustParseAddr("fd7a:115c:a1e0::1")}
	got := ifaceIPs("utun4", addrs)
	if virtualIface("utun4") || !slices.Equal(got, want) || !virtualIface("vmnet1") {
		t.Fatalf("tunnel addresses = %v, want %v and no VM addresses", got, want)
	}
	c := Config{Addr: ":20123", Discovery: true}
	listed, d := c.addressesFor(got, "20123", "studio", "")
	if d.On || listed[0].Kind != "vpn" || listed[1] != (spec.ServerAddress{Kind: "vpn", URL: "http://[fd7a:115c:a1e0::1]:20123"}) {
		t.Fatalf("VPN-only addresses = %v, discovery = %+v", listed, d)
	}
}

func TestPairingOnLANAndVPN(t *testing.T) {
	c := Config{Mode: spec.ModeLocal, Addr: "100.64.0.7:20123", PublicURL: "http://192.168.1.2:20123"}
	var b bytes.Buffer
	PrintAddresses(&b, c, "", true)
	wifi := strings.Index(b.String(), "On this network (Wi-Fi or Ethernet):")
	if wifi < 0 || strings.Index(b.String(), "On your VPN") <= wifi {
		t.Fatal("expected separate Wi-Fi and VPN pairing instructions, Wi-Fi first")
	}
	for _, address := range []string{c.PublicURL, "http://100.64.0.7:20123"} {
		var code bytes.Buffer
		printQR(&code, AddSourceLink(address))
		if strings.Count(b.String(), "cadenza login "+address+"\n") != 1 || !bytes.Contains(b.Bytes(), code.Bytes()) {
			t.Errorf("missing login line or QR for %s", address)
		}
	}
}

func TestServeBanner(t *testing.T) {
	c := Config{Mode: spec.ModeLocal, Addr: "127.0.0.1:20123", PublicURL: "https://studio.tail.ts.net", Discovery: true}
	var b bytes.Buffer
	PrintAddresses(&b, c, "", true)
	if !strings.Contains(b.String(), "on your VPN") || strings.Contains(b.String(), "Only this computer") || strings.Count(b.String(), "cadenza login "+c.PublicURL) != 1 {
		t.Fatal("expected a VPN address and pairing instructions, not a loopback-only warning")
	}
}

func TestLANAddresses(t *testing.T) {
	c := Config{Addr: ":20123", Discovery: true, PublicURL: "https://home.lan/"}
	lan := netip.MustParseAddr("192.168.1.20")
	vpn := netip.MustParseAddr("100.64.0.1")
	got, d := c.addressesFor([]netip.Addr{vpn, lan, lan}, "20123", "VM2.lan", "")
	want := []spec.ServerAddress{
		{Kind: "public", URL: "https://home.lan"},
		{Kind: "lan", URL: "http://192.168.1.20:20123"},
		{Kind: "mdns", URL: "http://vm2.local:20123"},
		{Kind: "vpn", URL: "http://100.64.0.1:20123"},
		{Kind: "this_computer", URL: "http://localhost:20123"},
	}
	if !slices.Equal(got, want) || !d.On || d.Reason != "" {
		t.Fatalf("addresses = %v, discovery = %+v", got, d)
	}
}

func TestDiscoveryInBannerAndAddresses(t *testing.T) {
	for _, tc := range []struct{ addr, mode, setting, reason string }{
		{"192.168.1.20:20123", "local", "", ""},
		{"192.168.1.20:20123", "local", "off", "CADENZA_DISCOVERY"},
		{"192.168.1.20:20123", "public", "", "Public mode"},
		{"127.0.0.1:20123", "local", "on", "CADENZA_ADDR=:20123"},
		{"localhost:20123", "local", "", "Only this computer"},
		{"[::1]:20123", "local", "", "Only this computer"},
		{"100.64.0.1:20123", "local", "", "no local network address"},
	} {
		c, err := LoadConfig(env(map[string]string{"CADENZA_ADDR": tc.addr, "CADENZA_MODE": tc.mode, "CADENZA_DISCOVERY": tc.setting}))
		if err != nil {
			t.Fatal(err)
		}
		addrs, d := c.Addresses("")
		var banner bytes.Buffer
		PrintAddresses(&banner, c, "", true)
		text := banner.String()
		if strings.Contains(text, "\x1b") || d.On != (tc.reason == "") || !strings.Contains(d.Reason, tc.reason) {
			t.Fatalf("%+v: discovery = %+v, banner: %q", tc, d, text)
		}
		if d.On {
			if !strings.Contains(text, "LAN discovery is on. Phones on the same Wi-Fi can find this server.") {
				t.Errorf("missing discovery hint: %s", text)
			}
		} else if !strings.Contains(text, "LAN discovery is off. "+d.Reason) || strings.Contains(text, ".local:") {
			t.Errorf("%+v: %v, banner: %s", tc, addrs, text)
		}
		if strings.HasPrefix(tc.addr, "localhost:") && len(addrs) != 1 {
			t.Errorf("localhost listed other interfaces: %v", addrs)
		}
	}
}

func TestQRForAdvertisedNameOnly(t *testing.T) {
	s := Server{accounts: account.NewService(account.Deps{}), cfg: Config{Addr: "192.168.1.20:20123", Discovery: true}}
	addrs, _ := s.cfg.Addresses("")
	for _, a := range addrs {
		if a.Kind != "mdns" {
			continue
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/server/qr.svg?url="+url.QueryEscape(a.URL), nil)
		rec := httptest.NewRecorder()
		s.serveQR(rec, req)
		want, err := qrSVG(AddSourceLink(a.URL))
		if err != nil || rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), want) {
			t.Fatalf("mDNS code: %d, %v", rec.Code, err)
		}
		s.cfg.Discovery = false
		rec = httptest.NewRecorder()
		s.serveQR(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("unadvertised name accepted: %d", rec.Code)
		}
		return
	}
	t.Fatal("no mDNS address")
}

// A server that listens on one address doesn't answer on localhost, so nothing
// it prints says so.
func TestBoundToOneAddress(t *testing.T) {
	for _, tc := range []struct{ addr, want string }{
		{"100.64.0.7:20123", "http://100.64.0.7:20123"},
		{"192.168.1.20:20123", "http://192.168.1.20:20123"},
		{"[fd7a:115c:a1e0::1]:20123", "http://[fd7a:115c:a1e0::1]:20123"},
		{"0.0.0.0:20123", "http://localhost:20123"},
		{"127.0.0.1:20123", "http://localhost:20123"},
	} {
		c, err := LoadConfig(func(k string) string {
			return map[string]string{"CADENZA_ADDR": tc.addr, "CADENZA_DATA_DIR": t.TempDir()}[k]
		})
		if err != nil {
			t.Fatal(err)
		}
		if c.PublicURL != tc.want || c.thisComputer("20123") != tc.want {
			t.Errorf("%s: public URL %s, this computer %s, want %s", tc.addr, c.PublicURL, c.thisComputer("20123"), tc.want)
		}
		var b bytes.Buffer
		PrintAddresses(&b, c, "cz_setup_abc", true)
		if got := strings.Contains(b.String(), "localhost"); got != strings.Contains(tc.want, "localhost") {
			t.Errorf("%s: localhost printed: %v\n%s", tc.addr, got, b.String())
		}
	}
}

func TestPublicQRUsesOnlyPublicAddress(t *testing.T) {
	const public = "https://example.com"
	s := Server{cfg: Config{Addr: ":20123", Mode: spec.ModeLocal}, accounts: account.NewService(account.Deps{Config: account.Config{ModeEnv: account.ModePublic}})}
	for _, tc := range []struct {
		address string
		want    int
	}{{"http://192.168.1.20:20123", http.StatusNotFound}, {public, http.StatusOK}} {
		s.cfg.PublicURL = tc.address
		w := httptest.NewRecorder()
		s.serveQR(w, httptest.NewRequest(http.MethodGet, "/api/v1/server/qr.svg?url="+tc.address, nil))
		if w.Code != tc.want {
			t.Errorf("%s: got %d, want %d", tc.address, w.Code, tc.want)
		}
	}
}
