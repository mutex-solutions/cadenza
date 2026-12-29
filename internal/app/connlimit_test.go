package app

import (
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"syscall"
	"testing"
	"time"
)

// The server's own listener has connlimit's limits: of too many connections
// that ask for nothing, the longest waiting one is closed.
func TestTheServerClosesConnectionsThatAskForNothing(t *testing.T) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := free.Addr().String()
	free.Close()
	srv := &http.Server{Addr: addr, ReadHeaderTimeout: time.Minute, Handler: http.NotFoundHandler()}
	listening, ended := make(chan struct{}), make(chan error, 1)
	go func() { ended <- listenAndServe(srv, func() { close(listening) }) }()
	defer srv.Close()
	select {
	case <-listening:
	case err := <-ended:
		t.Fatal(err)
	}
	var first, last net.Conn
	for range 1001 {
		last = dial(t, addr)
		defer last.Close()
		if first == nil {
			first = last
		}
	}
	if err := first.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("the longest waiting connection is still open: %v", err)
	}
	if err := last.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, err := last.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the newest connection was closed too: %v", err)
	}
}

// dial connects, again while the system turns it away: some reset a connection
// that comes before the server took the ones already waiting.
func dial(t *testing.T, addr string) net.Conn {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			return c
		}
		if !errors.Is(err, syscall.ECONNRESET) || time.Now().After(end) {
			t.Fatal(err)
		}
	}
}
