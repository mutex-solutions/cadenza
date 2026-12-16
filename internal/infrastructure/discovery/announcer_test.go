package discovery

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type multicastSend struct {
	data  []byte
	iface netip.Addr
}

type unicastSend struct {
	data []byte
	to   netip.AddrPort
}

// fakeTransport implements Transport over channels, with no socket.
type fakeTransport struct {
	ifaces    []netip.Prefix
	multicast chan multicastSend
	unicast   chan unicastSend
	incoming  chan Packet
	closed    chan struct{}
	closeOnce sync.Once
	closeN    atomic.Int32
}

func newFakeTransport(ifaces ...netip.Prefix) *fakeTransport {
	return &fakeTransport{ifaces: ifaces, multicast: make(chan multicastSend, 8), unicast: make(chan unicastSend, 8),
		incoming: make(chan Packet, 8), closed: make(chan struct{})}
}

func (f *fakeTransport) Interfaces() []netip.Prefix { return f.ifaces }

func (f *fakeTransport) SendMulticast(data []byte, iface netip.Addr) error {
	select {
	case f.multicast <- multicastSend{data: append([]byte(nil), data...), iface: iface}:
		return nil
	case <-f.closed:
		return net.ErrClosed
	}
}

func (f *fakeTransport) SendUnicast(data []byte, to netip.AddrPort) error {
	select {
	case f.unicast <- unicastSend{data: append([]byte(nil), data...), to: to}:
		return nil
	case <-f.closed:
		return net.ErrClosed
	}
}

func (f *fakeTransport) Receive() (Packet, error) {
	select {
	case p := <-f.incoming:
		return p, nil
	case <-f.closed:
		return Packet{}, net.ErrClosed
	}
}

func (f *fakeTransport) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	f.closeN.Add(1)
	return nil
}

type fakeTicker struct {
	ch      chan time.Time
	every   time.Duration
	stopped atomic.Bool
}

func newFakeTicker(d time.Duration) *fakeTicker {
	return &fakeTicker{ch: make(chan time.Time, 1), every: d}
}

func (t *fakeTicker) Chan() <-chan time.Time { return t.ch }
func (t *fakeTicker) Stop()                  { t.stopped.Store(true) }

func validConfig() Config {
	return Config{ServerID: "srv_test", Name: "build-box", Mode: "local", Version: "0.2.4", Addr: ":8080",
		Log: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)),
		Open: func(context.Context) (Transport, error) {
			return nil, errors.New("test transport not configured")
		}}
}

func builtAnnouncer(t *testing.T, cfg Config, ifaces ...netip.Prefix) *Announcer {
	t.Helper()
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a.targets, err = a.buildTargets(ifaces)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func probe(t *testing.T, nonce string) []byte {
	t.Helper()
	b, err := (Message{Cadenza: ProtocolVersion, Type: TypeProbe, Nonce: nonce}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHandleRepliesToProbe(t *testing.T) {
	a := builtAnnouncer(t, validConfig(), prefix("192.168.1.5", 24))
	from := netip.MustParseAddrPort("192.168.1.20:5555")
	now := time.Unix(1000, 0)
	reply, to, ok := a.handle(Packet{Data: probe(t, "Y2hhbGxlbmdl"), From: from}, now)
	if !ok || to != from {
		t.Fatalf("ok=%v to=%s", ok, to)
	}
	m, err := Decode(reply)
	if err != nil {
		t.Fatal(err)
	}
	if m.Type != TypeAnnounce || m.ServerID != "srv_test" || m.Name != "build-box" || m.Mode != "local" ||
		m.URL != "http://192.168.1.5:8080" || m.Version != "0.2.4" || m.Nonce != "" {
		t.Fatalf("reply = %+v", m)
	}
}

func TestHandlePicksReplyURLForProbesSubnet(t *testing.T) {
	a := builtAnnouncer(t, validConfig(), prefix("10.0.0.5", 24), prefix("192.168.1.5", 24))
	reply, _, ok := a.handle(Packet{Data: probe(t, "bm9uY2U"), From: netip.MustParseAddrPort("192.168.1.20:5555")}, time.Unix(1, 0))
	if !ok {
		t.Fatal("no reply")
	}
	m, err := Decode(reply)
	if err != nil {
		t.Fatal(err)
	}
	if m.URL != "http://192.168.1.5:8080" {
		t.Fatalf("reply url = %q, want the subnet's interface", m.URL)
	}
}

func TestHandleIgnoresNonPrivateSources(t *testing.T) {
	a := builtAnnouncer(t, validConfig(), prefix("192.168.1.5", 24))
	data := probe(t, "bm9uY2U")
	for _, src := range []string{"203.0.113.9:5555", "8.8.8.8:5555", "[2001:4860:4860::8888]:5555", "[fe80::1]:5555"} {
		if _, _, ok := a.handle(Packet{Data: data, From: netip.MustParseAddrPort(src)}, time.Unix(1, 0)); ok {
			t.Errorf("replied to public or link-local source %s", src)
		}
	}
	// Loopback (IPv4 and IPv6) is allowed so local tests and development work.
	for _, src := range []string{"127.0.0.1:5555", "[::1]:5555"} {
		if _, _, ok := a.handle(Packet{Data: data, From: netip.MustParseAddrPort(src)}, time.Unix(1, 0)); !ok {
			t.Errorf("loopback source %s must be allowed", src)
		}
	}
}

func TestHandleRateLimitsRepliesPerSource(t *testing.T) {
	a := builtAnnouncer(t, validConfig(), prefix("192.168.1.5", 24))
	data := probe(t, "bm9uY2U")
	from := netip.MustParseAddrPort("192.168.1.20:5555")
	other := netip.MustParseAddrPort("192.168.1.21:5555")
	t0 := time.Unix(1000, 0).Add(500 * time.Millisecond)
	if _, _, ok := a.handle(Packet{Data: data, From: from}, t0); !ok {
		t.Fatal("first probe not answered")
	}
	if _, _, ok := a.handle(Packet{Data: data, From: from}, t0.Add(ReplyInterval-time.Millisecond)); ok {
		t.Fatal("answered a second probe inside the 500ms window")
	}
	if _, _, ok := a.handle(Packet{Data: data, From: other}, t0.Add(ReplyInterval-time.Millisecond)); !ok {
		t.Fatal("rating one source blocked another")
	}
	if _, _, ok := a.handle(Packet{Data: data, From: from}, t0.Add(ReplyInterval)); !ok {
		t.Fatal("no answer after the 500ms window")
	}
}

func TestHandleIgnoresMalformedAndAnnounces(t *testing.T) {
	a := builtAnnouncer(t, validConfig(), prefix("192.168.1.5", 24))
	from := netip.MustParseAddrPort("192.168.1.20:5555")
	now := time.Unix(1, 0)
	// Encode rejects this, so hand the bytes over as a crafted datagram.
	bad := []byte(`{"cadenza":1,"type":"announce","server_id":"srv_test","name":"box","mode":"local","url":"http://user:pass@host:8080","version":"0.2.4"}`)
	cases := map[string][]byte{
		"garbage":                 []byte("not json"),
		"wrong version":           []byte(`{"cadenza":2,"type":"probe","nonce":"bm9uY2U"}`),
		"malformed announce":      bad,
		"own announce":            []byte(`{"cadenza":1,"type":"announce","server_id":"srv_test","name":"box","mode":"local","url":"http://host:1","version":"0.2.4"}`),
		"another server announce": []byte(`{"cadenza":1,"type":"announce","server_id":"srv_other","name":"box","mode":"local","url":"http://host:1","version":"0.2.4"}`),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, ok := a.handle(Packet{Data: data, From: from}, now); ok {
				t.Fatal("answered a malformed or announce message")
			}
		})
	}
}

func recv[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a discovery event")
		var zero T
		return zero
	}
}

func waitDone(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("announcer did not stop")
	}
}

func TestRunAnnouncesOnStartAndTickThenStops(t *testing.T) {
	tr := newFakeTransport(prefix("192.168.1.5", 24))
	tickers := make(chan *fakeTicker, 1)
	cfg := validConfig()
	cfg.Open = func(context.Context) (Transport, error) { return tr, nil }
	cfg.NewTicker = func(d time.Duration) Ticker {
		tk := newFakeTicker(d)
		tickers <- tk
		return tk
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { a.Run(ctx); done <- nil }()

	first := recv(t, tr.multicast)
	m, err := Decode(first.data)
	if err != nil {
		t.Fatal(err)
	}
	if first.iface != netip.MustParseAddr("192.168.1.5") || m.URL != "http://192.168.1.5:8080" || m.ServerID != "srv_test" {
		t.Fatalf("start announce = %+v decoded %+v", first, m)
	}
	tk := recv(t, tickers)
	if tk.every != AnnounceInterval {
		t.Fatalf("ticker interval = %s, want %s", tk.every, AnnounceInterval)
	}
	tk.ch <- time.Unix(1, 0)
	second := recv(t, tr.multicast)
	if !bytes.Equal(second.data, first.data) {
		t.Fatalf("periodic announce differs: %s", second.data)
	}
	cancel()
	waitDone(t, done)
	if tr.closeN.Load() != 1 {
		t.Fatalf("transport closed %d times, want once", tr.closeN.Load())
	}
	if !tk.stopped.Load() {
		t.Fatal("ticker was not stopped")
	}
}

func TestRunRepliesToProbe(t *testing.T) {
	tr := newFakeTransport(prefix("192.168.1.5", 24))
	tickers := make(chan *fakeTicker, 1)
	cfg := validConfig()
	cfg.Open = func(context.Context) (Transport, error) { return tr, nil }
	cfg.Now = func() time.Time { return time.Unix(1000, 0) }
	cfg.NewTicker = func(d time.Duration) Ticker {
		tk := newFakeTicker(d)
		tickers <- tk
		return tk
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { a.Run(ctx); done <- nil }()
	recv(t, tr.multicast)
	recv(t, tickers)
	from := netip.MustParseAddrPort("192.168.1.20:5555")
	tr.incoming <- Packet{Data: probe(t, "bm9uY2U"), From: from}
	reply := recv(t, tr.unicast)
	if reply.to != from {
		t.Fatalf("reply to %s, want %s", reply.to, from)
	}
	m, err := Decode(reply.data)
	if err != nil {
		t.Fatal(err)
	}
	if m.URL != "http://192.168.1.5:8080" || m.ServerID != "srv_test" {
		t.Fatalf("reply = %+v", m)
	}
	cancel()
	waitDone(t, done)
}

func TestRunWarnsOnceWhenMulticastUnavailable(t *testing.T) {
	var logs bytes.Buffer
	cfg := validConfig()
	cfg.Log = slog.New(slog.NewTextHandler(&logs, nil))
	cfg.Open = func(context.Context) (Transport, error) { return nil, errors.New("no multicast") }
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a.Run(context.Background())
	if got := strings.Count(logs.String(), "LAN discovery unavailable"); got != 1 {
		t.Fatalf("warning count = %d, logs: %s", got, logs.String())
	}
}

func TestRunSkipsLoopbackOnlyListen(t *testing.T) {
	called := atomic.Bool{}
	cfg := validConfig()
	cfg.Addr = "127.0.0.1:8080"
	cfg.Open = func(context.Context) (Transport, error) {
		called.Store(true)
		return newFakeTransport(prefix("127.0.0.1", 8)), nil
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a.Run(context.Background())
	if called.Load() {
		t.Fatal("loopback-only listen must skip discovery before opening the socket")
	}
}

func TestRunForcedLoopbackAnnouncesWithLoopbackURL(t *testing.T) {
	tr := newFakeTransport(prefix("127.0.0.1", 8))
	tickers := make(chan *fakeTicker, 1)
	cfg := validConfig()
	cfg.Addr = "127.0.0.1:8080"
	cfg.AllowLoopback = true
	cfg.Open = func(context.Context) (Transport, error) { return tr, nil }
	cfg.NewTicker = func(d time.Duration) Ticker {
		tk := newFakeTicker(d)
		tickers <- tk
		return tk
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { a.Run(ctx); done <- nil }()
	sent := recv(t, tr.multicast)
	m, err := Decode(sent.data)
	if err != nil {
		t.Fatal(err)
	}
	if m.URL != "http://127.0.0.1:8080" {
		t.Fatalf("forced loopback URL = %q", m.URL)
	}
	recv(t, tickers)
	cancel()
	waitDone(t, done)
}

func TestRunWithNoTargetsClosesTransport(t *testing.T) {
	tr := newFakeTransport(prefix("127.0.0.1", 8))
	cfg := validConfig()
	cfg.Open = func(context.Context) (Transport, error) { return tr, nil }
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a.Run(context.Background())
	if tr.closeN.Load() != 1 {
		t.Fatalf("transport closes = %d, want once", tr.closeN.Load())
	}
	select {
	case s := <-tr.multicast:
		t.Fatalf("unexpected multicast: %+v", s)
	default:
	}
}
