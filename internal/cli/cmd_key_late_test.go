//go:build linux || darwin

package cli

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// handClock is moved by hand, and looked at from several places at once.
type handClock struct {
	sync.Mutex
	since time.Duration
}

func (c *handClock) Awake() time.Duration { c.Lock(); defer c.Unlock(); return c.since }
func (c *handClock) Now() time.Time       { return time.Unix(100, 0) }
func (c *handClock) pass(d time.Duration) { c.Lock(); defer c.Unlock(); c.since += d }

// fullServer takes no call before room, on a clock that only sleeping moves.
type fullServer struct {
	sync.Mutex
	clock *handClock
	room  time.Duration
	wait  string
	state string
	how   int // the answer while there is no room, 429 where nothing is said; -1 is none
	heard []string
}

func (s *fullServer) RoundTrip(r *http.Request) (*http.Response, error) {
	s.Lock()
	defer s.Unlock()
	s.heard = append(s.heard, r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:])
	s.clock.pass(5 * time.Second) // the answer takes a while
	if s.clock.Awake() < s.room && s.how == -1 {
		return nil, errors.New("connection refused")
	}
	if s.clock.Awake() < s.room && s.how != 0 {
		return &http.Response{StatusCode: s.how, Body: io.NopCloser(strings.NewReader("<html>"))}, nil
	}
	if s.clock.Awake() < s.room {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {s.wait}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"kr_local","state":"` + s.state + `","result":"stopped"}`))}, nil
}

func fullKeeper(t *testing.T, s *fullServer) *keeper {
	t.Helper()
	h, _ := testKeeper(t)
	s.clock = &handClock{since: time.Hour}
	h.clock, h.a.HTTP = s.clock, &http.Client{Transport: s}
	h.a.Sleep = func(_ context.Context, d time.Duration) error { s.clock.pass(d); return nil }
	return h
}

// The wait counts from the answer. No server silences the question whether a
// key was stopped for longer than two minutes.
func TestKeyWaitAfterTheServersLimit(t *testing.T) {
	for wait, want := range map[string]time.Duration{"30": 30 * time.Second, "9223372036854775807": 2 * time.Minute, "3600": 2 * time.Minute} {
		s := &fullServer{room: 2 * time.Hour, wait: wait}
		h := fullKeeper(t, s)
		if alive, got := h.live(t.Context()); !alive || got != want {
			t.Errorf("after %s: %s, alive %t", wait, got, alive)
		}
		if stopped, got := h.stopped(t.Context(), h.plan.ID); stopped || got != want {
			t.Errorf("once, after %s: %s, stopped %t", wait, got, stopped)
		}
	}
	s := &fullServer{room: time.Hour + 6*time.Second, wait: "90", state: "closed"}
	h := fullKeeper(t, s)
	h.plan.Deadline = 600
	began := s.clock.Awake()
	sender, _ := testKeySocket(t)
	if got := h.poll(t.Context(), sender, began, nil, nil); got != w.Stopped || s.clock.Awake() != began+5*time.Second+90*time.Second+5*time.Second {
		t.Errorf("%q after %s", got, s.clock.Awake()-began)
	}
}

// How a command and its key ended reaches the server also where that had no
// room at first: in order, and nothing waits for it.
func TestKeyEndReachesAFullServerLater(t *testing.T) {
	s := &fullServer{room: time.Hour + 100*time.Second, wait: "30", state: "live"}
	h := fullKeeper(t, s)
	h.reportEnd(t.Context(), w.Statement{ID: h.plan.ID, Attempt: 1}, launch.Ending{Code: 0}, "")
	h.end(t.Context(), h.plan.ID, w.EndLost)
	if !slices.Equal(s.heard, []string{w.OpReport}) {
		t.Fatalf("called %q", s.heard)
	}
	<-h.afterwards(t.Context(), nil)
	if n := len(s.heard); n < 3 || n > 6 || !slices.Equal(s.heard[n-2:], []string{w.OpReport, w.OpEnd}) {
		t.Errorf("called %q", s.heard)
	}
	if h.afterwards(t.Context(), nil) != nil {
		t.Error("something is left to be said")
	}
}

// A server that is away or in trouble when a command ends hears of it later as
// well. It is asked again less and less often.
func TestKeyEndReachesAServerThatWasAway(t *testing.T) {
	for _, how := range []int{-1, 500, 502, 503} {
		s := &fullServer{room: time.Hour + 5*time.Minute, how: how, state: "live"}
		h := fullKeeper(t, s)
		h.reportEnd(t.Context(), w.Statement{ID: h.plan.ID, Attempt: 1}, launch.Ending{Code: 0}, "")
		h.end(t.Context(), h.plan.ID, w.EndLost)
		if done := h.afterwards(t.Context(), nil); done != nil {
			<-done
		}
		if n := len(s.heard); n < 3 || n > 12 || !slices.Equal(s.heard[n-2:], []string{w.OpReport, w.OpEnd}) {
			t.Errorf("%d: called %q", how, s.heard)
		}
	}
}

// A browser may end long after its key. What became of its folder is said then,
// also where the server has no room at that moment.
func TestKeyBrowserThatStaysIsSaidLater(t *testing.T) {
	s := &fullServer{room: time.Hour + 100*time.Second, wait: "30", state: "live"}
	h := fullKeeper(t, s)
	h.filled.Store(&w.Statement{ID: h.plan.ID, Op: w.OpReport, Attempt: 1, Method: w.Fill, Result: w.Worked})
	gone := make(chan struct{})
	done := h.afterwards(t.Context(), gone)
	h.browserKept(t.Context())
	close(gone)
	<-done
	if !h.allSaid() || len(s.heard) < 2 {
		t.Errorf("called %q, all said %t", s.heard, h.allSaid())
	}
}
