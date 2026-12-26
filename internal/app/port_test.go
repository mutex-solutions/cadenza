package app

import (
	"context"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"testing"
)

// Without CADENZA_ADDR the first start picks a free port and saves it; the next
// start reuses it; a taken port is replaced and reported.
func TestListenPortIsPickedSavedAndReused(t *testing.T) {
	dir := t.TempDir()
	c, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": dir}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != "" || !c.AutoListen() {
		t.Fatalf("before resolving: %q", c.Addr)
	}
	if note, err := c.ResolveListen(); err != nil || note != "" {
		t.Fatalf("first start: %q %v", note, err)
	}
	first := c.Addr
	if port, _ := readListen(dir); port != 0 {
		t.Fatalf("port %d is saved before the server has its database", port)
	}
	if err := c.SaveListen(); err != nil {
		t.Fatal(err)
	}
	port, _ := readListen(dir)
	if port < portMin || port > portMax || first != ":"+itoa(port) || c.PublicURL != "http://localhost:"+itoa(port) {
		t.Fatalf("picked %d, addr %q, url %q", port, first, c.PublicURL)
	}
	again, _ := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": dir}))
	if _, err := again.ResolveListen(); err != nil || again.Addr != first {
		t.Fatalf("restart: %q, want %q (%v)", again.Addr, first, err)
	}
	takenPortMoves(t, dir, first)
}

// takenPortMoves holds the saved port and checks the next start moves.
func takenPortMoves(t *testing.T, dir, first string) {
	t.Helper()
	l, err := net.Listen("tcp", first)
	if err != nil {
		t.Skip("can't hold the port:", err)
	}
	defer l.Close()
	taken, _ := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": dir}))
	note, err := taken.ResolveListen()
	if err != nil || taken.Addr == first || !strings.Contains(note, "is in use") {
		t.Fatalf("taken: %q %q %v", taken.Addr, note, err)
	}
}

// A second server for the same data, as when the start command is given twice,
// stops at the database and leaves the saved port of the one that runs.
func TestSecondServerLeavesTheSavedPort(t *testing.T) {
	dir := t.TempDir()
	start := func() (*Server, error) {
		c, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": dir}))
		if err != nil {
			t.Fatal(err)
		}
		return New(context.Background(), c, "test", slog.New(slog.DiscardHandler))
	}
	first, err := start()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	port, _ := readListen(dir)
	l, err := net.Listen("tcp", ":"+itoa(port))
	if err != nil {
		t.Skip("can't hold the port:", err)
	}
	defer l.Close()
	if second, err := start(); err == nil {
		second.Close()
		t.Fatal("two servers opened one database")
	}
	if now, _ := readListen(dir); port == 0 || now != port {
		t.Fatalf("saved port %d, want the running server's %d", now, port)
	}
}

func TestExplicitAddrIsKept(t *testing.T) {
	c, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_ADDR": "127.0.0.1:8123"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ResolveListen(); err != nil || c.Addr != "127.0.0.1:8123" || c.PublicURL != "http://localhost:8123" {
		t.Fatalf("%q %q %v", c.Addr, c.PublicURL, err)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
