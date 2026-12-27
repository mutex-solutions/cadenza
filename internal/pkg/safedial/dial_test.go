package safedial

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

// Whoever dials by hand is held to the same addresses as Client.
func TestDialerReachesOnlyPublicAddresses(t *testing.T) {
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, addr := range []string{l.Addr().String(), "[::1]:1", "10.0.0.1:443", "169.254.169.254:80", "[fd00::1]:443"} {
		if c, err := Dialer(Options{})(t.Context(), "tcp", addr); !errors.Is(err, ErrNotPublic) || c != nil {
			t.Errorf("%s: %v", addr, err)
		}
	}
	c, err := Dialer(Options{AllowLoopback: true})(t.Context(), "tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if _, err := Dialer(Options{AllowLoopback: true})(t.Context(), "tcp", "10.0.0.1:443"); !errors.Is(err, ErrNotPublic) {
		t.Errorf("allowing this computer allows more: %v", err)
	}
}

func TestDialerStopsWithItsCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if c, err := Dialer(Options{AllowLoopback: true})(ctx, "tcp", "127.0.0.1:1"); !errors.Is(err, context.Canceled) || c != nil {
		t.Errorf("%v", err)
	}
	ctx, cancel = context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	if _, err := Dialer(Options{AllowLoopback: true})(ctx, "tcp", "127.0.0.1:1"); err == nil {
		t.Error("dials after its time")
	}
}
