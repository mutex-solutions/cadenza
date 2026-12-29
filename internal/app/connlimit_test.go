package app

import (
	"errors"
	"io"
	"net"
	"net/http"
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
	var first net.Conn
	for i := range 1001 {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if i == 0 {
			first = c
		}
	}
	if err := first.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("the longest waiting connection is still open: %v", err)
	}
}
