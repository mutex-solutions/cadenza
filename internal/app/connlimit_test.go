package app

import (
	"errors"
	"io"
	"net"
	"net/http"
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
	first := dial(t, addr)
	if first == nil {
		t.Fatal("the first connection was turned away")
	}
	closed := make(chan error, 1)
	go func() {
		_, err := first.Read(make([]byte, 1))
		closed <- err
	}()
	// Some systems drop connections that come before the server took the ones
	// already waiting, and the client doesn't always hear of it: more are made
	// until the server has its thousand.
	for n := range 3000 {
		dial(t, addr)
		if n < 1000 {
			continue
		}
		select {
		case err := <-closed:
			if !errors.Is(err, io.EOF) {
				t.Fatalf("the longest waiting connection: %v", err)
			}
			return
		case <-time.After(5 * time.Millisecond):
		}
	}
	t.Fatal("the longest waiting connection is still open")
}

// dial opens a connection until the test ends, or none when the system turns
// it away.
func dial(t *testing.T, addr string) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if errors.Is(err, syscall.ECONNRESET) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}
