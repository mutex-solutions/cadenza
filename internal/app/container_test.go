// A server in a container never shows the container's own addresses as the
// way to connect.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// containerConfig is the image's configuration (CADENZA_ADDR=:8080) with vars on top.
func containerConfig(t *testing.T, vars map[string]string) Config {
	t.Helper()
	m := map[string]string{"CADENZA_ADDR": ":8080", "CADENZA_DATA_DIR": t.TempDir()}
	for k, v := range vars {
		m[k] = v
	}
	c, err := LoadConfig(env(m))
	if err != nil {
		t.Fatal(err)
	}
	c.InContainer()
	return c
}

var bridgeIP = []netip.Addr{netip.MustParseAddr("172.17.0.6")}

func TestContainerWithoutAPublicURLListsNoAddress(t *testing.T) {
	c := containerConfig(t, nil)
	got, d := c.addressesFor(bridgeIP, "8080", "8ed643f609e4", "")
	if len(got) != 0 || d.On || d.Reason != containerNoAddressReason {
		t.Fatalf("addresses = %v, discovery = %+v", got, d)
	}
	if c.Discovery {
		t.Fatal("LAN discovery announces the container's own address")
	}
	var b bytes.Buffer
	PrintAddresses(&b, c, "cz_setup_abc", true)
	text := b.String()
	for _, want := range []string{"http://localhost:<port>", "-p <port>:8080", "LAN discovery is off. The server runs in a container",
		"Paste this setup token when asked:\n  cz_setup_abc", "-e CADENZA_PUBLIC_URL=http://<this computer's address>:<port>"} {
		if !strings.Contains(text, want) {
			t.Errorf("banner misses %q:\n%s", want, text)
		}
	}
	for _, not := range []string{"172.", ".local", "localhost:8080", "cadenza login", "open the localhost address", "scan this"} {
		if strings.Contains(text, not) {
			t.Errorf("banner has %q:\n%s", not, text)
		}
	}
}

func TestContainerShowsItsPublicURL(t *testing.T) {
	c := containerConfig(t, map[string]string{"CADENZA_PUBLIC_URL": "http://192.168.1.20:24817"})
	got, d := c.addressesFor(bridgeIP, "8080", "8ed643f609e4", "")
	want := []spec.ServerAddress{{Kind: "lan", URL: "http://192.168.1.20:24817"}, {Kind: "this_computer", URL: "http://localhost:24817"}}
	if !slices.Equal(got, want) || d.On || d.Reason != containerReason {
		t.Fatalf("addresses = %v, discovery = %+v", got, d)
	}
	var b bytes.Buffer
	PrintAddresses(&b, c, "", true)
	text := b.String()
	if !strings.Contains(text, "cadenza login http://192.168.1.20:24817") || !strings.Contains(text, "scan this to add http://192.168.1.20:24817") ||
		strings.Contains(text, "172.") || strings.Contains(text, ":8080") {
		t.Fatalf("banner:\n%s", text)
	}
	// Behind an HTTPS proxy the published port is not known, so no localhost line.
	proxied := containerConfig(t, map[string]string{"CADENZA_PUBLIC_URL": "https://cadenza.home.lan", "CADENZA_MODE": "local"})
	got, _ = proxied.addressesFor(bridgeIP, "8080", "x", "")
	if !slices.Equal(got, []spec.ServerAddress{{Kind: "public", URL: "https://cadenza.home.lan"}}) {
		t.Fatalf("behind a proxy: %v", got)
	}
}

// The Compose stacks without up.sh say only http://localhost:<published port>.
func TestContainerOnLocalhostNamesThePublishedPort(t *testing.T) {
	c := containerConfig(t, map[string]string{"CADENZA_PUBLIC_URL": "http://localhost:24680"})
	got, d := c.addressesFor(bridgeIP, "8080", "x", "")
	if !slices.Equal(got, []spec.ServerAddress{{Kind: "this_computer", URL: "http://localhost:24680"}}) || d.Reason != containerNoAddressReason {
		t.Fatalf("addresses = %v, discovery = %+v", got, d)
	}
	var b bytes.Buffer
	PrintAddresses(&b, c, "", true)
	if text := b.String(); !strings.Contains(text, "-e CADENZA_PUBLIC_URL=http://<this computer's address>:24680") ||
		strings.Contains(text, "172.") || strings.Contains(text, "8080") {
		t.Fatalf("banner:\n%s", text)
	}
}

// CADENZA_DISCOVERY=on says the container shares the host's network: its
// interfaces are then the computer's own.
func TestContainerOnTheHostNetworkListsInterfaces(t *testing.T) {
	c := containerConfig(t, map[string]string{"CADENZA_DISCOVERY": "on"})
	got, d := c.addressesFor([]netip.Addr{netip.MustParseAddr("192.168.1.20")}, "8080", "studio", "")
	want := []spec.ServerAddress{{Kind: "lan", URL: "http://192.168.1.20:8080"}, {Kind: "mdns", URL: "http://studio.local:8080"},
		{Kind: "this_computer", URL: "http://localhost:8080"}}
	if !slices.Equal(got, want) || !d.On {
		t.Fatalf("addresses = %v, discovery = %+v", got, d)
	}
}

func TestTheAddressAClientUsedIsListed(t *testing.T) {
	c := containerConfig(t, nil)
	for used, kind := range map[string]string{
		"http://192.168.1.20:24817":      "lan",
		"http://nas.local:24817":         "mdns",
		"http://nas:24817":               "lan",
		"https://box.tail1234.ts.net":    "vpn",
		"http://100.64.0.7:24817":        "vpn",
		"http://localhost:24817":         "",
		"http://127.0.0.1:24817":         "",
		"http://172.17.0.6:8080":         "", // the container's own address
		"https://cadenza.example.com":    "",
		"http://203.0.113.9:24817":       "",
		"ftp://192.168.1.20":             "",
		"http://192.168.1.20:24817/path": "lan",
		"":                               "",
	} {
		got, _ := c.addressesFor(bridgeIP, "8080", "x", used)
		switch {
		case kind == "" && len(got) != 0:
			t.Errorf("%q listed: %v", used, got)
		case kind != "" && (len(got) != 1 || got[0].Kind != kind || !strings.HasPrefix(used, got[0].URL)):
			t.Errorf("%q: %v, want kind %s", used, got, kind)
		}
	}
	// Outside a container the address is added to the server's own, once.
	plain := Config{Addr: ":20123", Discovery: true, Mode: spec.ModeLocal}
	lan := []netip.Addr{netip.MustParseAddr("192.168.1.20")}
	for _, used := range []string{"http://192.168.1.20:20123", "http://cadenza.lan"} {
		got, _ := plain.addressesFor(lan, "20123", "", used)
		n := 0
		for _, a := range got {
			if a.URL == used {
				n++
			}
		}
		if n != 1 || got[len(got)-1].Kind != "this_computer" {
			t.Errorf("%q: %v", used, got)
		}
	}
}

func TestPublicURLOnAPrivateAddressIsNotCalledPublic(t *testing.T) {
	for raw, kind := range map[string]string{"http://192.168.1.20:24817": "lan", "http://100.64.0.7:24817": "vpn",
		"https://cadenza.example.com": "public", "https://home.lan": "public"} {
		got, _ := Config{Addr: "127.0.0.1:20123", PublicURL: raw}.addressesFor(nil, "20123", "", "")
		if got[0].URL != raw || got[0].Kind != kind {
			t.Errorf("%s: %v, want %s", raw, got[0], kind)
		}
	}
}

// The web app asks a server in a container for its addresses: the one the
// browser used comes back, and the QR code for it is drawn.
func TestContainerTellsTheBrowserTheAddressItUsed(t *testing.T) {
	s, err := New(context.Background(), containerConfig(t, nil), "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	get := func(host, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host, r.RemoteAddr = host, "172.17.0.1:50000" // Docker's bridge, as a published port delivers it
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	const lan = "http://192.168.1.20:24817"
	var v spec.Version
	if err := json.Unmarshal(get("192.168.1.20:24817", "/api/v1/version").Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(v.Addresses, []spec.ServerAddress{{Kind: "lan", URL: lan}}) || v.Discovery == nil || v.Discovery.Reason != containerReason {
		t.Fatalf("addresses = %v, discovery = %+v", v.Addresses, v.Discovery)
	}
	if !v.SetupNeeded || !v.SetupTokenNeeded {
		t.Fatalf("a browser in front of a published port needs the setup token: %+v", v)
	}
	qr := "/api/v1/server/qr.svg?url=" + url.QueryEscape(lan)
	if w := get("192.168.1.20:24817", qr); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<svg") {
		t.Fatalf("QR code for the address in use: %d", w.Code)
	}
	if w := get("localhost:24817", qr); w.Code != http.StatusNotFound {
		t.Fatalf("QR code for an address nobody used: %d", w.Code)
	}
	v = spec.Version{}
	if err := json.Unmarshal(get("localhost:24817", "/api/v1/version").Body.Bytes(), &v); err != nil || len(v.Addresses) != 0 ||
		v.Discovery == nil || v.Discovery.Reason != containerNoAddressReason {
		t.Fatalf("localhost is no address for a phone: %v, %+v, %v", v.Addresses, v.Discovery, err)
	}
}

// The log of a server in a container names no address of its own, and does
// not say to open it on this computer: only the token sets it up.
func TestContainerLogNamesNoAddressOfItsOwn(t *testing.T) {
	logOf := func(c Config) string {
		var b bytes.Buffer
		log := slog.New(slog.NewTextHandler(&b, nil))
		s, err := New(context.Background(), c, "test", log)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		log.Info("cadenza server listening", s.listening()...)
		s.saveSetupToken()
		return b.String()
	}
	text := logOf(containerConfig(t, nil))
	if !strings.Contains(text, "not set up yet: enter this setup token when asked") || !strings.Contains(text, "addr=:8080") {
		t.Fatalf("log:\n%s", text)
	}
	for _, not := range []string{"on this computer", "public_url", "localhost"} {
		if strings.Contains(text, not) {
			t.Errorf("log has %q:\n%s", not, text)
		}
	}
	if text := logOf(containerConfig(t, map[string]string{"CADENZA_PUBLIC_URL": "http://192.168.1.20:24817"})); !strings.Contains(text, "public_url=http://192.168.1.20:24817") {
		t.Fatalf("a set address is logged:\n%s", text)
	}
	plain, err := LoadConfig(env(map[string]string{"CADENZA_ADDR": "127.0.0.1:20123", "CADENZA_DATA_DIR": t.TempDir()}))
	if err != nil {
		t.Fatal(err)
	}
	if text := logOf(plain); !strings.Contains(text, "open it on this computer, or enter this setup token") ||
		!strings.Contains(text, "public_url=http://localhost:20123") {
		t.Fatalf("outside a container:\n%s", text)
	}
}
