// Addresses, discovery status and QR codes must agree about the listener.

package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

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
			if !strings.Contains(text, "LAN discovery is on. Phones on the same Wi-Fi (same subnet) can find this server.") {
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
	s := Server{cfg: Config{Addr: "192.168.1.20:20123", Discovery: true}}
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
