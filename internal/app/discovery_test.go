package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery"
)

func TestLoadConfigDiscovery(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
		fail bool
	}{
		{"local default on", nil, true, false},
		{"local explicit on", map[string]string{"CADENZA_DISCOVERY": "on"}, true, false},
		{"local explicit ON", map[string]string{"CADENZA_DISCOVERY": "ON"}, true, false},
		{"local explicit off", map[string]string{"CADENZA_DISCOVERY": "off"}, false, false},
		{"public default off", map[string]string{"CADENZA_MODE": "public"}, false, false},
		{"public auto mode off", map[string]string{"CADENZA_PUBLIC_URL": "https://cadenza.example.com"}, false, false},
		{"public explicit on", map[string]string{"CADENZA_MODE": "public", "CADENZA_DISCOVERY": "on"}, true, false},
		{"public explicit off", map[string]string{"CADENZA_MODE": "public", "CADENZA_DISCOVERY": "off"}, false, false},
		{"invalid", map[string]string{"CADENZA_DISCOVERY": "maybe"}, false, true},
	}
	for _, c := range cases {
		cfg, err := LoadConfig(env(c.env))
		if (err != nil) != c.fail {
			t.Errorf("%s: error %v, want fail=%v", c.name, err, c.fail)
			continue
		}
		if !c.fail && cfg.Discovery != c.want {
			t.Errorf("%s: Discovery=%v, want %v", c.name, cfg.Discovery, c.want)
		}
	}
}

func TestDiscoveryNameClipsAtRuneBoundary(t *testing.T) {
	if got := discoveryNameFrom("box", nil); got != "box" {
		t.Fatalf("short name = %q", got)
	}
	if got := discoveryNameFrom("", errors.New("no host name")); got != "Cadenza" {
		t.Fatalf("fallback = %q", got)
	}
	long := strings.Repeat("😀", 64)
	if got := discoveryNameFrom("abc"+strings.Repeat("🇻🇳", 20), nil); got != "abc"+strings.Repeat("🇻🇳", 14) {
		t.Errorf("a name of flags is cut to %+q", got)
	}
	got := discoveryNameFrom(long, nil)
	if len(got) > maxDiscoveryNameBytes || len(got) > 128 || !utf8.ValidString(got) || !strings.HasPrefix(long, got) {
		t.Fatalf("clipped name has %d bytes, valid=%v, prefix=%v", len(got), utf8.ValidString(got), strings.HasPrefix(long, got))
	}
}

func TestDiscoverySettingsUseHostnameAndAddr(t *testing.T) {
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_ADDR": ":18080"}))
	if err != nil {
		t.Fatal(err)
	}
	s := infrastructureSettings(cfg, "0.2.4")
	if s.Addr != ":18080" || !s.Discovery || s.ServerName == "" || s.ServerName != discoveryName() || s.Mode != "local" {
		t.Fatalf("discovery settings = %+v", s)
	}
}

func TestServerBuildsDiscoveryAnnouncer(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": t.TempDir()}))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), cfg, "0.2.4", log)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.discovery == nil {
		t.Fatal("discovery is on by default, so New must build its announcer")
	}
	offCfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_DISCOVERY": "off"}))
	if err != nil {
		t.Fatal(err)
	}
	off, err := New(context.Background(), offCfg, "0.2.4", log)
	if err != nil {
		t.Fatal(err)
	}
	defer off.Close()
	if off.discovery != nil {
		t.Fatal("CADENZA_DISCOVERY=off must not build an announcer")
	}
	publicCfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_MODE": "public"}))
	if err != nil {
		t.Fatal(err)
	}
	public, err := New(context.Background(), publicCfg, "0.2.4", log)
	if err != nil {
		t.Fatal(err)
	}
	defer public.Close()
	if public.discovery != nil {
		t.Fatal("discovery is off by default in Public mode")
	}
}

type fakeDiscoveryTransport struct {
	multicast chan []byte
	closed    chan struct{}
	closeOnce sync.Once
}

func newFakeDiscoveryTransport() *fakeDiscoveryTransport {
	return &fakeDiscoveryTransport{multicast: make(chan []byte, 4), closed: make(chan struct{})}
}

func (f *fakeDiscoveryTransport) Interfaces() []netip.Prefix {
	return []netip.Prefix{netip.PrefixFrom(netip.MustParseAddr("192.168.1.5"), 24)}
}

func (f *fakeDiscoveryTransport) SendMulticast(data []byte, _ netip.Addr) error {
	select {
	case f.multicast <- append([]byte(nil), data...):
		return nil
	case <-f.closed:
		return net.ErrClosed
	}
}

func (f *fakeDiscoveryTransport) SendUnicast([]byte, netip.AddrPort) error { return nil }

func (f *fakeDiscoveryTransport) Receive() (discovery.Packet, error) {
	<-f.closed
	return discovery.Packet{}, net.ErrClosed
}

func (f *fakeDiscoveryTransport) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	return nil
}

func TestRunStartsAndStopsDiscovery(t *testing.T) {
	s := newServer(t)
	s.cfg.Addr = "127.0.0.1:0"
	tr := newFakeDiscoveryTransport()
	ann, err := discovery.New(discovery.Config{ServerID: "srv_test", Name: "box", Mode: "local", Version: "0.2.4",
		Addr: ":8080", Log: s.log, Open: func(context.Context) (discovery.Transport, error) { return tr, nil }})
	if err != nil {
		t.Fatal(err)
	}
	s.discovery = ann
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case data := <-tr.multicast:
		if !strings.Contains(string(data), `"url":"http://192.168.1.5:8080"`) {
			t.Fatalf("start announce = %s", data)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the server did not start its discovery announcer")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not wait for the discovery announcer to stop")
	}
	select {
	case <-tr.closed:
	default:
		t.Fatal("the discovery transport was not closed on shutdown")
	}
}
