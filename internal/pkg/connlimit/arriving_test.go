package connlimit

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/pipenet"
)

// got is what a handler read of an upload.
type got struct {
	from string
	n    int64
	err  error
	took time.Duration
}

// uploads serves a handler that reads each body whole, with the server's own
// ReadTimeout of a minute, and gives test a way to send one of size bytes.
func uploads(t *testing.T, test func(send func(size int) net.Conn, read <-chan got)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		read := make(chan got, 2*maxArriving)
		srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, IdleTimeout: 2 * time.Minute,
			Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				start := time.Now()
				n, err := io.Copy(io.Discard, r.Body)
				read <- got{r.URL.Path, n, err, time.Since(start)}
			})}
		ln := pipenet.Listen()
		go func() { _ = Serve(srv, ln) }()
		// net/http rests a moment before it closes a connection that was still sending.
		defer time.Sleep(time.Second)
		defer srv.Close()
		made := 0
		test(func(size int) net.Conn {
			c, err := ln.Dial()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { c.Close() })
			if _, err := fmt.Fprintf(c, "PUT /%d HTTP/1.1\r\nHost: x\r\nContent-Length: %d\r\n\r\n", made, size); err != nil {
				t.Fatal(err)
			}
			made++
			// The server has to have the request: of too many connections without one it ends the first.
			synctest.Wait()
			return c
		}, read)
		synctest.Wait()
	})
}

// sendAt sends size bytes, rate a second, until the server takes no more.
func sendAt(c net.Conn, size, rate int) {
	for size > 0 {
		time.Sleep(time.Second)
		n, err := c.Write(make([]byte, min(size, rate)))
		if size -= n; err != nil {
			return
		}
	}
}

func TestALargeUploadArrivesOnASlowNetwork(t *testing.T) {
	const size = 25 << 20
	uploads(t, func(send func(int) net.Conn, read <-chan got) {
		go sendAt(send(size), size, 60_000)
		if g := <-read; g.err != nil || g.n != size || g.took < 7*time.Minute {
			t.Fatalf("read %d bytes in %v, then %v", g.n, g.took, g.err)
		}
	})
}

func TestAnUploadThatGoesSilentEnds(t *testing.T) {
	uploads(t, func(send func(int) net.Conn, read <-chan got) {
		c := send(1 << 20)
		if _, err := c.Write(make([]byte, 100)); err != nil {
			t.Fatal(err)
		}
		if g := <-read; !errors.Is(g.err, ErrSlow) || g.took != stall {
			t.Fatalf("ended after %v with %v", g.took, g.err)
		}
	})
}

// A pause shorter than that is no reason to end it.
func TestAnUploadMayPause(t *testing.T) {
	const size = 1 << 20
	uploads(t, func(send func(int) net.Conn, read <-chan got) {
		c := send(size)
		go func() {
			sendAt(c, size/2, 60_000)
			time.Sleep(stall - 5*time.Second)
			sendAt(c, size/2, 60_000)
		}()
		if g := <-read; g.err != nil || g.n != size {
			t.Fatalf("read %d bytes in %v, then %v", g.n, g.took, g.err)
		}
	})
}

func TestAnUploadThatDripsEnds(t *testing.T) {
	const size = 25 << 20
	uploads(t, func(send func(int) net.Conn, read <-chan got) {
		go sendAt(send(size), size, 1<<10)
		if g := <-read; !errors.Is(g.err, ErrSlow) || g.took < stall || g.took > 2*stall+time.Second {
			t.Fatalf("ended after %v with %v", g.took, g.err)
		}
	})
}

// One address sends as slowly as it may, over as many connections as it can:
// a slow honest upload among them arrives.
func TestSlowUploadsNeverTakeThePlaceOfAFasterOne(t *testing.T) {
	const size = 5 << 20
	uploads(t, func(send func(int) net.Conn, read <-chan got) {
		go sendAt(send(size), size, 60_000)
		for range maxArriving + 5 {
			go sendAt(send(size), size, 3<<10)
		}
		for range 6 {
			if g := <-read; !errors.Is(g.err, ErrSlow) || g.from == "/0" || g.took > slowAfter+2*time.Second {
				t.Fatalf("%s ended after %v with %v, want the slowest, once they count as slow", g.from, g.took, g.err)
			}
		}
		if g := <-read; g.from != "/0" || g.err != nil || g.n != size {
			t.Fatalf("%s: read %d bytes in %v, then %v", g.from, g.n, g.took, g.err)
		}
	})
}

// Once the whole body is here nothing ends the request while the server works
// on it, also when the handler reads past the end.
func TestARequestThatArrivedMayTakeItsTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ended := make(chan error, 1)
		srv := &http.Server{ReadTimeout: time.Minute, Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			for range 2 {
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					t.Error(err)
				}
			}
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Minute):
			}
			ended <- r.Context().Err()
		})}
		ln := pipenet.Listen()
		go func() { _ = Serve(srv, ln) }()
		defer srv.Close()
		c, err := ln.Dial()
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		go func() { _, _ = io.Copy(io.Discard, c) }()
		if _, err := io.WriteString(c, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 2\r\n\r\nhi"); err != nil {
			t.Fatal(err)
		}
		if err := <-ended; err != nil {
			t.Fatal(err)
		}
	})
}

// Uploads that are over within a minute take no place: an address may send any
// number of them at once.
func TestQuickUploadsTakeNoPlace(t *testing.T) {
	const size = 30 * 60_000
	uploads(t, func(send func(int) net.Conn, read <-chan got) {
		for range maxArriving + 5 {
			go sendAt(send(size), size, 60_000)
		}
		for range maxArriving + 5 {
			if g := <-read; g.err != nil || g.n != size {
				t.Fatalf("%s: read %d bytes in %v, then %v", g.from, g.n, g.took, g.err)
			}
		}
	})
}

// A request that arrived whole has left its place: the server works on it for
// as long as it needs, also when its address then has too many slow uploads.
func TestARequestThatArrivedIsNotEndedForOthers(t *testing.T) {
	const size = 90 * 60_000
	synctest.Test(t, func(t *testing.T) {
		ended := make(chan error, 1)
		srv := &http.Server{ReadTimeout: time.Minute, Handler: (&arriving{most: 2}).handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			if r.URL.Path != "/first" {
				return
			}
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Minute):
			}
			ended <- r.Context().Err()
		}))}
		ln := pipenet.Listen()
		go func() { _ = srv.Serve(listener{ln}) }()
		// net/http rests a moment before it closes a connection that was still sending.
		defer time.Sleep(time.Second)
		defer srv.Close()
		send := func(path string) net.Conn {
			c, err := ln.Dial()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { c.Close() })
			if _, err := fmt.Fprintf(c, "PUT %s HTTP/1.1\r\nHost: x\r\nContent-Length: %d\r\n\r\n", path, size); err != nil {
				t.Fatal(err)
			}
			go func() { _, _ = io.Copy(io.Discard, c) }()
			return c
		}
		sendAt(send("/first"), size, 60_000)
		// Three more, faster over the whole than the first is by the time they count as slow.
		for range 3 {
			go sendAt(send("/next"), size, 60_000)
		}
		if err := <-ended; err != nil {
			t.Fatalf("the request that had arrived ended with: %v", err)
		}
	})
}

// An upload that lost its place while the server was busy with what it had
// read ends with its next read.
func TestAnUploadThatLostItsPlaceReadsNoMore(t *testing.T) {
	b := &body{ReadCloser: io.NopCloser(strings.NewReader("more")), rc: http.NewResponseController(httptest.NewRecorder()), all: &arriving{}, began: time.Now()}
	b.end()
	if n, err := b.Read(make([]byte, 4)); n != 0 || !errors.Is(err, ErrSlow) {
		t.Fatalf("read %d bytes, then %v", n, err)
	}
}

// An upload that is over leaves its place.
func TestAnUploadLeavesItsPlace(t *testing.T) {
	a := &arriving{most: 1}
	b := &body{all: a, key: "192.0.2.1", began: time.Now()}
	a.slow(b)
	b.done()
	if len(a.by) != 0 {
		t.Fatalf("%d addresses are still noted", len(a.by))
	}
}
