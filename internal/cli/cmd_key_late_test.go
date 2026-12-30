//go:build linux || darwin

package cli

import (
	"context"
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

// fullServer takes no call before room, on a clock that only sleeping moves.
type fullServer struct {
	sync.Mutex
	clock *keySleep
	room  time.Duration
	wait  string
	state string
	heard []string
}

func (s *fullServer) RoundTrip(r *http.Request) (*http.Response, error) {
	s.Lock()
	defer s.Unlock()
	s.heard = append(s.heard, r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:])
	s.clock.since += 5 * time.Second // the answer takes a while
	if s.clock.since < s.room {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {s.wait}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"kr_local","state":"` + s.state + `","result":"stopped"}`))}, nil
}

func fullKeeper(t *testing.T, s *fullServer) *keeper {
	t.Helper()
	h, _ := testKeeper(t)
	s.clock = &keySleep{since: time.Hour}
	h.clock, h.a.HTTP = s.clock, &http.Client{Transport: s}
	h.a.Sleep = func(_ context.Context, d time.Duration) error { s.clock.since += d; return nil }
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
	began := s.clock.since
	sender, _ := testKeySocket(t)
	if got := h.poll(t.Context(), sender, began, nil, nil); got != w.Stopped || s.clock.since != began+5*time.Second+90*time.Second+5*time.Second {
		t.Errorf("%q after %s", got, s.clock.since-began)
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
