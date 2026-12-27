package gate

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	kh "github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// A wrong pass frees no place: one that doesn't take its refusal still holds
// its own, until the gate stops waiting for it.
func TestAWrongPassFreesNoPlace(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.use.Places = 1
		stranger := w.tunnel()
		stranger.send(strings.Replace(get, pass, "wrong", 1))
		synctest.Wait()
		if next := w.open(); next.ask("CONNECT "+name+":443 HTTP/1.1\r\nHost: "+name+"\r\n\r\n") != 0 {
			t.Error("a wrong pass gave its place to another connection")
		}
		time.Sleep(sayTime)
		if err := stranger.over(); err != nil {
			t.Error(err)
		}
		if code := w.tunnel().ask(get); code != 200 {
			t.Errorf("once it is gone: %d", code)
		}
	})
}

// quiet is a lease whose end nobody was told of yet: only a look shows it.
type quiet struct {
	context.Context
	ended atomic.Bool
}

func (q *quiet) Err() error {
	if q.ended.Load() {
		return context.Canceled
	}
	return nil
}

// renewed has leave all the time, but its first lease ends.
type renewed struct {
	kh.Permit
	lease *quiet
}

func (r renewed) Lease() (context.Context, error) { return r.lease, nil }

// The lease a request began with is looked at again before the gate connects
// and before it sends, though there is new leave by then.
func TestARequestKeepsItsLease(t *testing.T) {
	each(t, map[string]int{"while it waited for a place": 0, "while it connected": 1}, func(t *testing.T, w *world, dials int) {
		lease := &quiet{Context: context.Background()}
		w.g.Permit = renewed{w.permit, lease}
		if dials == 0 {
			w.use.started = func() { lease.ended.Store(true) }
		} else {
			w.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
				lease.ended.Store(true)
				return w.toService(ctx, network, addr)
			}
		}
		if code := w.tunnel().ask(get); code != 503 {
			t.Errorf("got %d", code)
		}
		w.want(1, 0, dials)
		if len(w.heads) != 0 {
			t.Error("the service got the key")
		}
	})
}

// A lease that is over already counts nothing, though there is new leave, and
// the counter waits under the same lease as the request.
func TestTheCounterGetsTheLease(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		lease := &quiet{Context: context.Background()}
		w.g.Permit = renewed{w.permit, lease}
		if code := w.tunnel().ask(get); code != 200 {
			t.Errorf("got %d", code)
		}
		if w.use.lease != lease {
			t.Error("the counter waits under another lease")
		}
		lease.ended.Store(true)
		if code := w.tunnel().ask(get); code != 503 {
			t.Errorf("under a lease that is over: %d", code)
		}
		w.want(1, 200, 1)
	})
}

// Whatever else the swapper has against a request is a 400. It takes no
// count, and frees no place while the program doesn't take its refusal.
func TestARequestTheSwapperRefuses(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.swap.out, w.use.Places = errors.New("two passes"), 1
		if code := w.tunnel().ask(get); code != 400 {
			t.Errorf("got %d", code)
		}
		synctest.Wait()
		stranger := w.tunnel()
		stranger.send(get)
		synctest.Wait()
		if w.open().ask("CONNECT "+name+":443 HTTP/1.1\r\nHost: "+name+"\r\n\r\n") != 0 {
			t.Error("a refused request gave its place to another connection")
		}
		w.want(0, 0, 0)
	})
}

// The pass is asked for with every request, not once for a connection.
func TestEveryRequestShowsThePass(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		l := w.tunnel()
		if code := l.ask(get); code != 200 {
			t.Errorf("got %d", code)
		}
		if code := l.ask(strings.Replace(get, pass, "wrong", 1)); code != 407 {
			t.Errorf("a wrong pass later: %d", code)
		}
		if err := l.over(); err != nil {
			t.Error(err)
		}
		w.want(1, 200, 1)
	})
}

// The end of the leave, or of the minute, also ends a connection to the
// service that is still being made.
func TestConnectingEndsWithTheRequest(t *testing.T) {
	each(t, map[string]func(w *world){
		"the leave":  func(w *world) { w.permit.Pause() },
		"the minute": func(*world) { time.Sleep(requestTime) },
	}, func(t *testing.T, w *world, end func(w *world)) {
		never := make(chan struct{})
		defer close(never)
		w.dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
			select {
			case <-ctx.Done():
			case <-never:
			}
			return nil, errors.New("not connected")
		}
		l := w.tunnel()
		l.send(get)
		synctest.Wait()
		end(w)
		if err := l.over(); err != nil {
			t.Error(err)
		}
		w.want(1, 0, 1)
	})
}

// ahead sends its CONNECT together with the first bytes of TLS.
type ahead struct {
	net.Conn
	connect string
}

func (a *ahead) Write(p []byte) (int, error) {
	_, err := a.Conn.Write(append([]byte(a.connect), p...))
	a.connect = ""
	return len(p), err
}

func (a *ahead) Read(p []byte) (int, error) {
	const answer = "HTTP/1.1 200 Connection established\r\n\r\n"
	n, err := a.Conn.Read(p)
	return copy(p, strings.TrimPrefix(string(p[:n]), answer)), err
}

// What a program sends before it read the answer to its CONNECT isn't lost.
func TestAProgramMaySendAhead(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		l := w.open()
		c := tls.Client(&ahead{l.raw, "CONNECT " + name + ":443 HTTP/1.1\r\nHost: " + name + "\r\n\r\n"}, &tls.Config{ServerName: name, RootCAs: w.program})
		l.c, l.r = c, bufio.NewReader(c)
		time.AfterFunc(passTime, func() { l.raw.Close() })
		if err := c.Handshake(); err != nil {
			t.Fatal(err)
		}
		if code := l.ask(get); code != 200 {
			t.Errorf("got %d", code)
		}
	})
}
