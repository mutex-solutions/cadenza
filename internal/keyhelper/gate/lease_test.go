package gate

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// half is a service that sends half of its reply and then nothing.
func half(c net.Conn, _ *http.Request) {
	_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 80000\r\n\r\n"+strings.Repeat("x", 40000))
	_, _ = io.Copy(io.Discard, c)
}

// Four replies are half read and a fifth request waits. The leave stops for a
// moment: all five are cut, the fifth was never counted, and what comes while
// there is no leave gets 503. Later only new requests run.
func TestLostLeaveCutsEverything(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.reply = half
		var all []*line
		for range 5 {
			l := w.tunnel()
			l.send(get)
			synctest.Wait()
			all = append(all, l)
		}
		for _, l := range all[:4] {
			if resp, err := http.ReadResponse(l.r, nil); err != nil || resp.StatusCode != 200 {
				t.Fatalf("no reply begins: %v", err)
			}
		}
		w.want(4, 0, 4)
		late := w.tunnel()
		w.permit.Pause()
		if code := late.ask(get); code != 503 {
			t.Errorf("without leave: %d", code)
		}
		w.permit.Allow()
		for _, l := range all {
			if err := l.over(); err != nil {
				t.Error(err)
			}
		}
		if got := len(w.use.done); got != 4 {
			t.Errorf("done was called %d times", got)
		}
		w.reply = says(okay)
		if code := w.tunnel().ask(get); code != 200 {
			t.Errorf("after it came back: %d", code)
		}
		w.want(5, 200, 5)
	})
}

// The end of the grant cuts an idle connection, one that waits for the
// service, and one whose program doesn't read, and Serve comes back at once.
func TestEndOfTheGrantCuts(t *testing.T) {
	each(t, map[string]struct {
		reply func(net.Conn, *http.Request)
		raw   string
		uses  int
	}{
		"idle":                       {nil, "", 0},
		"the service is slow":        {func(c net.Conn, _ *http.Request) { _, _ = io.Copy(io.Discard, c) }, get, 1},
		"the program does not read":  {half, get, 1},
		"the program takes no error": {nil, "POST" + get, 0},
	}, func(t *testing.T, w *world, c struct {
		reply func(net.Conn, *http.Request)
		raw   string
		uses  int
	}) {
		ctx, stop := context.WithCancel(t.Context())
		w.ctx, w.reply = ctx, c.reply
		l := w.tunnel()
		l.send(c.raw)
		synctest.Wait()
		stop()
		if err := l.over(); err != nil {
			t.Error(err)
		}
		w.want(c.uses, 0, c.uses)
	})
}

// A program that goes away takes its request with it. One that still waited
// for a place was not counted.
func TestProgramThatLeavesEndsItsRequest(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		gone := make(chan struct{}, 4)
		w.reply = func(c net.Conn, _ *http.Request) {
			_, _ = io.Copy(io.Discard, c)
			gone <- struct{}{}
		}
		var all []*line
		for range 5 {
			l := w.tunnel()
			l.send(get)
			synctest.Wait()
			all = append(all, l)
		}
		for i := range all {
			l := all[len(all)-1-i] // the waiting one first
			l.raw.Close()
			if err := l.over(); err != nil {
				t.Error(err)
			}
			if len(gone) != i {
				t.Errorf("%d connections to the service ended, want %d", len(gone), i)
			}
		}
		w.want(4, 0, 4)
	})
}

func TestARequestHasAMinute(t *testing.T) {
	each(t, map[string]int{"in time": 200, "late": 0}, func(t *testing.T, w *world, want int) {
		w.reply = func(c net.Conn, q *http.Request) {
			if want == 0 {
				_, _ = io.Copy(io.Discard, c)
				return
			}
			time.Sleep(time.Minute - 1)
			says(okay)(c, q)
		}
		l, begun := w.tunnel(), time.Now()
		if code := l.ask(get); code != want {
			t.Errorf("%d, want %d", code, want)
		}
		if took := time.Since(begun); want == 0 && took != time.Minute {
			t.Errorf("cut after %s", took)
		}
		w.want(1, want, 1)
	})
}

// A connection that is cut gets no answer, whichever end is noticed first.
func TestACutConnectionHearsNothing(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		gone, stop := context.WithCancel(t.Context())
		stop()
		var out strings.Builder
		(&conn{}).say(gone, &out, 502)
		if out.Len() != 0 {
			t.Errorf("said %q", out.String())
		}
	})
}

// The time a request waits for its place is not part of its minute.
func TestWaitingForAPlaceTakesNoTime(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.reply = func(c net.Conn, q *http.Request) {
			time.Sleep(40 * time.Second)
			says(okay)(c, q)
		}
		codes := make(chan int, 5)
		for range 5 {
			l := w.tunnel()
			go func() { codes <- l.ask(get) }()
		}
		for range 5 {
			if code := <-codes; code != 200 {
				t.Errorf("got %d", code)
			}
		}
		w.want(5, 200, 5)
	})
}

// Ten seconds are for sending a head, not for the request or the rest after it.
func TestAProgramMayRest(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.reply = func(c net.Conn, q *http.Request) {
			time.Sleep(11 * time.Second)
			says(okay)(c, q)
		}
		l := w.tunnel()
		for range 3 {
			if code := l.ask(get); code != 200 {
				t.Errorf("got %d", code)
			}
			time.Sleep(11 * time.Second)
		}
	})
}

func TestUsedUp(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.use.Limit = 500
		l := w.tunnel()
		for range 500 {
			if code := l.ask(get); code != 200 {
				t.Fatalf("got %d", code)
			}
		}
		if code := l.ask(get); code != 429 {
			t.Errorf("number 501: %d", code)
		}
		w.want(500, 200, 500)
	})
}

// Either clock ends the grant, on a kept connection too. A moment before it,
// the key still works.
func TestNothingAfterTheDeadline(t *testing.T) {
	each(t, map[string][2]time.Duration{
		"the time of day": {10 * time.Minute, 0},
		"the time passed": {0, 10 * time.Minute},
	}, func(t *testing.T, w *world, by [2]time.Duration) {
		w.clock.Move(by[0]-min(by[0], 1), by[1]-min(by[1], 1))
		l := w.tunnel()
		if code := l.ask(get); code != 200 {
			t.Errorf("before the end: %d", code)
		}
		w.clock.Move(min(by[0], 1), min(by[1], 1))
		if code := l.ask(get); code != 503 {
			t.Errorf("at the end: %d", code)
		}
		w.want(1, 200, 1)
	})
}

// The leave is looked at again after the wait for a place, and again before
// the key is sent. The deadline stands for it, for it cuts nothing by itself.
func TestLeaveIsCheckedAgain(t *testing.T) {
	each(t, map[string]struct {
		spoil func(w *world)
		dials int
	}{
		"while it waited for a place": {func(w *world) { w.use.started = func() { w.clock.Move(time.Hour, 0) } }, 0},
		"while it connected": {func(w *world) {
			w.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
				w.clock.Move(time.Hour, 0)
				return w.toService(ctx, network, addr)
			}
		}, 1},
	}, func(t *testing.T, w *world, c struct {
		spoil func(w *world)
		dials int
	}) {
		c.spoil(w)
		if code := w.tunnel().ask(get); code != 503 {
			t.Errorf("got %d", code)
		}
		w.want(1, 0, c.dials)
		if len(w.heads) != 0 {
			t.Errorf("the service got %q", w.heads)
		}
	})
}

// A new lease that began meanwhile doesn't help a request of the old one.
func TestAnotherLeaveIsNotThisOne(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		old, err := w.permit.Lease()
		if err != nil {
			t.Fatal(err)
		}
		c := &conn{Deps: w.deps(), g: w.g}
		if !c.open(t.Context(), old) {
			t.Error("a running lease is refused")
		}
		w.permit.Pause()
		if c.open(t.Context(), context.Background()) {
			t.Error("open without leave")
		}
		w.permit.Allow()
		if c.open(t.Context(), old) {
			t.Error("open under the old lease")
		}
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		if c.open(gone, context.Background()) {
			t.Error("open for a program that left")
		}
	})
}

func TestProgramMayAskForTheEnd(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		l := w.tunnel()
		if code := l.ask(strings.Replace(get, "\r\n\r\n", "\r\nConnection: close\r\n\r\n", 1)); code != 200 {
			t.Errorf("got %d", code)
		}
		if err := l.over(); err != nil {
			t.Error(err)
		}
	})
}
