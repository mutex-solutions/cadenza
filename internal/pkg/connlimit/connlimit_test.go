package connlimit

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/pipenet"
)

// serving runs h behind Serve in a synctest bubble and gives test a client's
// connection that has sent one request, and what ended the handler.
func serving(t *testing.T, h func(w http.ResponseWriter, r *http.Request) error, test func(c net.Conn, ended <-chan error)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ended := make(chan error, 1)
		srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, IdleTimeout: 2 * time.Minute,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ended <- h(w, r) })}
		ln := pipenet.Listen()
		go func() { _ = Serve(srv, ln) }()
		defer srv.Close()
		c, err := ln.Dial()
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		test(c, ended)
	})
}

const fileSize = 30 << 20

// file answers with 30 MB in one write, as a page or a small file is written.
func file(w http.ResponseWriter, _ *http.Request) error {
	w.Header().Set("Content-Length", fmt.Sprint(fileSize))
	_, err := w.Write(make([]byte, fileSize))
	return err
}

// slowly reads rate bytes per second.
type slowly struct {
	r    io.Reader
	rate int
}

func (s slowly) Read(b []byte) (int, error) {
	time.Sleep(time.Second)
	return io.ReadFull(s.r, b[:min(len(b), s.rate)])
}

func TestALargeFileArrivesOnASlowNetwork(t *testing.T) {
	serving(t, file, func(c net.Conn, ended <-chan error) {
		start := time.Now()
		res, err := http.ReadResponse(bufio.NewReaderSize(slowly{c, 20 << 10}, 20<<10), nil)
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, res.Body)
		if err != nil || n != fileSize {
			t.Fatalf("got %d bytes after %v, then %v", n, time.Since(start), err)
		}
		if took := time.Since(start); took < 25*time.Minute {
			t.Fatalf("the client was not slow: %v", took)
		}
		if err := <-ended; err != nil {
			t.Fatal(err)
		}
	})
}

func TestAClientThatStopsReadingIsLetGo(t *testing.T) {
	serving(t, file, func(c net.Conn, ended <-chan error) {
		if _, err := io.ReadFull(c, make([]byte, 100<<10)); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if err := <-ended; err == nil {
			t.Fatal("the whole file was written")
		}
		// The part it was reading and the next one.
		if took := time.Since(start); took > 2*stall {
			t.Fatalf("it was held for %v", took)
		}
		synctest.Wait()
		if _, err := io.Copy(io.Discard, c); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAClientThatDripsIsLetGo(t *testing.T) {
	serving(t, file, func(c net.Conn, ended <-chan error) {
		var reader sync.WaitGroup
		defer reader.Wait()
		defer c.Close()
		reader.Go(func() {
			for {
				time.Sleep(time.Minute)
				if _, err := io.ReadFull(c, make([]byte, 100)); err != nil {
					return
				}
			}
		})
		start := time.Now()
		if err := <-ended; err == nil || time.Since(start) > 5*time.Minute {
			t.Fatalf("it was held for %v, then %v", time.Since(start), err)
		}
	})
}

// Quiet time isn't the client's: an event stream and a long wait last.
func TestAnEventStreamStaysOpen(t *testing.T) {
	stream := func(w http.ResponseWriter, r *http.Request) error {
		for range 6 {
			select {
			case <-r.Context().Done():
				return r.Context().Err()
			case <-time.After(10 * time.Minute):
			}
			if _, err := io.WriteString(w, "data: x\n\n"); err != nil {
				return err
			}
			if err := http.NewResponseController(w).Flush(); err != nil {
				return err
			}
		}
		return nil
	}
	serving(t, stream, func(c net.Conn, ended <-chan error) {
		res, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(res.Body)
		if err != nil || len(b) != 6*len("data: x\n\n") {
			t.Fatalf("got %q, then %v", b, err)
		}
		if err := <-ended; err != nil {
			t.Fatal(err)
		}
	})
}

// A handler's own, shorter deadline holds.
func TestAHandlersOwnDeadlineHolds(t *testing.T) {
	h := func(w http.ResponseWriter, r *http.Request) error {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return err
		}
		return file(w, r)
	}
	serving(t, h, func(c net.Conn, ended <-chan error) {
		var reader sync.WaitGroup
		defer reader.Wait()
		defer c.Close()
		reader.Go(func() { _, _ = io.Copy(io.Discard, slowly{c, 20 << 10}) })
		start := time.Now()
		if err := <-ended; err == nil || time.Since(start) != 5*time.Second {
			t.Fatalf("ended after %v with %v", time.Since(start), err)
		}
	})
}

// from is a connection of one address.
type from struct {
	net.Conn
	addr   string
	closed bool
}

func (f *from) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.ParseIP(f.addr), Port: 1}
}

func (f *from) Close() error { f.closed = true; return nil }

func TestOneAddressKeepsOnlySoManyConnectionsWithoutARequest(t *testing.T) {
	w := &waiting{most: 2}
	open := func(addr string, states ...http.ConnState) *from {
		c := &from{addr: addr}
		for _, s := range append([]http.ConnState{http.StateNew}, states...) {
			w.changed(c, s)
		}
		return c
	}
	busy := open("192.0.2.1", http.StateActive)
	first := open("192.0.2.1", http.StateActive, http.StateIdle)
	second := open("192.0.2.1")
	other := open("192.0.2.2")
	if first.closed || second.closed {
		t.Fatal("closed below the limit")
	}
	third := open("192.0.2.1")
	if !first.closed || second.closed || third.closed || busy.closed || other.closed {
		t.Fatalf("closed: first %v, second %v, third %v, busy %v, other %v", first.closed, second.closed, third.closed, busy.closed, other.closed)
	}
	for _, c := range []*from{busy, first, second, other, third} {
		w.changed(c, http.StateClosed)
	}
	if len(w.by) != 0 || len(w.at) != 0 {
		t.Fatalf("%d addresses and %d connections are still noted", len(w.by), len(w.at))
	}
	// One network of IPv6 addresses is one address.
	a := open("2001:db8::1")
	open("2001:db8::2")
	open("2001:db8::3")
	if !a.closed {
		t.Fatal("addresses of one /64 are counted apart")
	}
}

// A connection over the limit is closed for real, and the newest is served.
func TestTheNewestConnectionIsServed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := &http.Server{ReadHeaderTimeout: time.Hour, Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})}
		ln := pipenet.Listen()
		go func() { _ = Serve(srv, ln) }()
		defer srv.Close()
		conns := make([]net.Conn, maxWaiting+1)
		for i := range conns {
			c, err := ln.Dial()
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			conns[i] = c
		}
		synctest.Wait()
		if _, err := conns[0].Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
			t.Fatalf("the longest waiting connection: %v", err)
		}
		last := conns[maxWaiting]
		if _, err := io.WriteString(last, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		if res, err := http.ReadResponse(bufio.NewReader(last), nil); err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("the newest connection: %v", err)
		}
	})
}
