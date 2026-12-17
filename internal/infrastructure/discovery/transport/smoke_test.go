//go:build discovery_smoke

package transport_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery/transport"
)

// TestSmokeProbe sends one probe to the discovery group and prints every
// server that answers. Run it by hand while servers are running (see
// docs/maintainers/lan-discovery.md).
func TestSmokeProbe(t *testing.T) {
	for _, m := range probe(t, 2*time.Second, 0) {
		fmt.Printf("name=%s mode=%s url=%s version=%s server_id=%s\n", m.Name, m.Mode, m.URL, m.Version, m.ServerID)
	}
}

// TestSmokeAnnouncers starts two real announcers on this host and checks that
// one probe receives both announcements.
func TestSmokeAnnouncers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	check, err := transport.Listen(ctx)
	if err != nil {
		t.Skipf("multicast is unavailable on this host: %v", err)
	}
	if len(check.Interfaces()) == 0 {
		_ = check.Close()
		t.Skip("no up multicast IPv4 interface")
	}
	if err := check.Close(); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for i, addr := range []string{":18080", ":18081"} {
		ann, err := discovery.New(discovery.Config{ServerID: fmt.Sprintf("smoke-%d", i), Name: fmt.Sprintf("smoke-box-%d", i),
			Mode: "local", Version: "smoke", Addr: addr, Log: log, Open: transport.Listen})
		if err != nil {
			t.Fatal(err)
		}
		go ann.Run(ctx)
	}
	msgs := probe(t, 5*time.Second, 2)
	if len(msgs) < 2 {
		t.Fatalf("got %d announcements, want 2", len(msgs))
	}
	for _, m := range msgs {
		fmt.Printf("name=%s mode=%s url=%s version=%s server_id=%s\n", m.Name, m.Mode, m.URL, m.Version, m.ServerID)
	}
}

// probe sends probes every 200ms until want announcements arrive or timeout
// ends; want 0 waits for the timeout and returns everything received.
func probe(t *testing.T, timeout time.Duration, want int) []discovery.Message {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	group := &net.UDPAddr{IP: net.ParseIP(discovery.Group), Port: discovery.Port}
	data, err := (discovery.Message{Cadenza: discovery.ProtocolVersion, Type: discovery.TypeProbe,
		Nonce: base64.RawURLEncoding.EncodeToString([]byte("cadenza-smoke"))}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(timeout)
	nextProbe := time.Now()
	sent := false
	seen := map[string]bool{}
	var out []discovery.Message
	buf := make([]byte, discovery.MaxDatagram)
	for {
		now := time.Now()
		if now.After(deadline) || (want > 0 && len(out) >= want) {
			return out
		}
		if !sent || (want > 0 && !now.Before(nextProbe)) {
			if _, err := conn.WriteToUDP(data, group); err != nil {
				t.Fatal(err)
			}
			sent = true
			nextProbe = now.Add(200 * time.Millisecond)
		}
		wait := deadline.Sub(now)
		if want > 0 {
			wait = min(nextProbe.Sub(now), deadline.Sub(now))
		}
		if err := conn.SetReadDeadline(now.Add(wait)); err != nil {
			t.Fatal(err)
		}
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			t.Fatal(err)
		}
		m, err := discovery.Decode(buf[:n])
		if err != nil {
			t.Fatalf("malformed reply: %v", err)
		}
		if m.Type != discovery.TypeAnnounce {
			continue
		}
		key := m.ServerID + "\x00" + m.URL
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, m)
	}
}
