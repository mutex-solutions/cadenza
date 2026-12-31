//go:build linux || darwin

package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keyfill"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
	clock  *handClock
	room   time.Duration
	wait   string
	state  string
	result string // "stopped" where nothing is said
	how    int    // the answer while there is no room, 429 where nothing is said; -1 is none, and -2 one that is cut
	heard  []string
}

func (s *fullServer) RoundTrip(r *http.Request) (*http.Response, error) {
	s.Lock()
	defer s.Unlock()
	s.heard = append(s.heard, r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:])
	s.clock.pass(5 * time.Second) // the answer takes a while
	if s.clock.Awake() < s.room && s.how == -1 {
		return nil, errors.New("connection refused")
	}
	if s.clock.Awake() < s.room && s.how == -2 {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"kr_local",`))}, nil
	}
	if s.clock.Awake() < s.room && s.how != 0 {
		return &http.Response{StatusCode: s.how, Body: io.NopCloser(strings.NewReader("<html>"))}, nil
	}
	if s.clock.Awake() < s.room {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {s.wait}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"kr_local","state":"` + s.state + `","result":"` + cmp.Or(s.result, w.Stopped) + `"}`))}, nil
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
		if stopped, got := h.stopped(t.Context(), h.plan.ID); stopped != "" || got != want {
			t.Errorf("once, after %s: %s, stopped %q", wait, got, stopped)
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
	for _, how := range []int{-1, -2, 200, 403, 500, 502, 503} {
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

// While the person decides, a server may start again. That ends nothing: it is
// asked on until it answers, or until the time for an answer is over.
func TestKeyWaitsForAServerThatIsAway(t *testing.T) {
	for _, how := range []int{-1, -2, 200, 403, 500, 502, 503} {
		for room, want := range map[time.Duration]string{time.Minute: w.Refused, time.Hour: w.Expired} {
			s := &fullServer{room: time.Hour + room, how: how, state: "closed", result: w.Refused}
			h := fullKeeper(t, s)
			h.plan.Deadline = 600
			sender, _ := testKeySocket(t)
			if got := h.poll(t.Context(), sender, s.clock.Awake(), nil, nil); got != want || want == w.Refused && slices.Contains(s.heard, w.OpEnd) {
				t.Errorf("%d for %s: %q, called %q", how, room, got, s.heard)
			}
		}
	}
}

// staleServer refuses each call for its time.
func staleServer(heard *[]string) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		*heard = append(*heard, r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:])
		return &http.Response{StatusCode: 409, Body: io.NopCloser(strings.NewReader(`{"error":{"kind":"conflict","reason":"stale"}}`))}, nil
	}
}

// A clock that went wrong while the person decides is said at once, as it is
// before anybody is asked.
func TestKeySaysThatTheClockIsWrongWhileItWaits(t *testing.T) {
	h := fullKeeper(t, &fullServer{})
	var heard []string
	h.plan.Deadline, h.a.HTTP = 600, &http.Client{Transport: staleServer(&heard)}
	sender, _ := testKeySocket(t)
	if got := h.poll(t.Context(), sender, h.clock.Awake(), nil, nil); got != kernel.ReasonStale || !slices.Equal(heard, []string{w.OpCheck, w.OpEnd}) {
		t.Errorf("%q, called %q", got, heard)
	}
	if h.allSaid() {
		t.Error("the end is forgotten, though a clock can be put right")
	}
}

// Stop is only heard by asking. A key that can't be checked for two minutes
// ends, one for a time and the command of one given once; a word in between
// begins them anew.
func TestKeyThatCannotBeCheckedEnds(t *testing.T) {
	for name, transport := range map[string]http.RoundTripper{"away": &fullServer{room: 9 * time.Hour, how: -1}, "a wrong clock": staleServer(new([]string))} {
		for _, once := range []bool{false, true} {
			s, _ := transport.(*fullServer)
			if s == nil {
				s = &fullServer{}
			}
			h := fullKeeper(t, s)
			broken := &http.Client{Transport: transport}
			h.a.HTTP = broken
			ends := func() bool {
				if once {
					why, _ := h.stopped(t.Context(), h.plan.ID)
					return why == unheard
				}
				alive, _ := h.live(t.Context())
				return !alive && h.why == unheard && h.over == w.EndLost
			}
			for i, step := range []time.Duration{0, 100 * time.Second, 0, 100 * time.Second, 121 * time.Second} {
				s.clock.pass(step)
				if h.a.HTTP = broken; i == 2 {
					h.a.HTTP = &http.Client{Transport: &fullServer{clock: s.clock, state: "live"}}
				}
				if want := i == 4; ends() != want {
					t.Errorf("%s, once %t, step %d: ends %t", name, once, i, !want)
				}
			}
		}
	}
}

// The server hears why such a run ended, and the agent too.
func TestKeyThatCouldNotBeCheckedSaysSo(t *testing.T) {
	h, f := testKeeper(t)
	h.reportEnd(t.Context(), w.Statement{ID: h.plan.ID, Attempt: 1}, launch.Ending{Code: 137, How: launch.Cut}, unheard)
	f.Lock()
	if len(f.receipts) != 1 || f.receipts[0].Reason != "unheard" || f.receipts[0].Status != 137 {
		t.Errorf("reported %+v", f.receipts)
	}
	f.Unlock()
	errs, err := os.Create(filepath.Join(t.TempDir(), "errors"))
	must(t, err)
	defer errs.Close()
	h.a.Stdin, h.a.Stdout, h.a.Stderr = errs, errs, errs
	sender, caller := testKeySocket(t)
	keyWrite(sender, notHeard)
	err = h.follow(t.Context(), caller, keyArgs{}, keyReply{Execute: true, ID: h.plan.ID, Deadline: h.clock.Awake() + time.Hour})
	said, _ := os.ReadFile(errs.Name())
	var exit *exitError
	if !errors.As(err, &exit) || exit.code != 137 || !strings.Contains(string(said), "for two minutes") {
		t.Errorf("%v, %q", err, said)
	}
}

// An older server refuses a report with a reason that it doesn't know. It hears
// how the run ended all the same, in words that it has, also where it was away
// at first: the person must not read that the command still runs.
func TestKeyEndReachesAServerThatDoesNotKnowTheReason(t *testing.T) {
	for _, c := range []struct {
		why   endedBy
		knows []string
		want  string
	}{
		{unheard, []string{"unheard", w.Lost}, "unheard"}, {unheard, []string{w.Lost}, w.Lost}, {unheard, nil, ""},
		{w.Stopped, []string{w.Stopped}, w.Stopped}, {w.Stopped, nil, ""}, {w.Expired, nil, ""},
	} {
		for _, away := range []bool{false, true} {
			s := &fullServer{how: -1, state: "live"}
			if away {
				s.room = time.Hour + 5*time.Minute
			}
			h := fullKeeper(t, s)
			var took []w.Statement
			h.a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				var p w.Post
				must(t, json.NewDecoder(r.Body).Decode(&p))
				said, err := w.ParseStatement([]byte(p.Statement))
				must(t, err)
				resp, err := s.RoundTrip(r)
				if err != nil || said.Op != w.OpReport {
					return resp, err
				}
				if said.Reason != "" && !slices.Contains(c.knows, said.Reason) {
					return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":{"kind":"invalid","message":"the message is broken"}}`))}, nil
				}
				took = append(took, said)
				return resp, nil
			})}
			h.reportEnd(t.Context(), w.Statement{ID: h.plan.ID, Attempt: 1}, launch.Ending{Code: 137, How: launch.Cut}, c.why)
			h.end(t.Context(), h.plan.ID, w.EndLost)
			if done := h.afterwards(t.Context(), nil); done != nil {
				<-done
			}
			if len(took) != 1 || took[0].Result != w.Failed || took[0].Status != 137 || took[0].Reason != c.want || s.heard[len(s.heard)-1] != w.OpEnd {
				t.Errorf("%s, a server that knows %q, away %t: it took %+v, called %q", c.why, c.knows, away, took, s.heard)
			}
		}
	}
}

// A server that couldn't read a request was there. The agent hears that, not that
// it is offline, and there is no request that would have to end.
func TestKeyThatTheServerCannotReadIsNotOffline(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	f.mode = "unread"
	got := run(3, "use", "TOKEN", "--why", "read", "--", emptyProgram)
	f.Lock()
	defer f.Unlock()
	if strings.Contains(got, "offline") || !strings.Contains(got, "no key: unread.") || !strings.Contains(got, "cadenza upgrade") || len(f.ends) != 0 {
		t.Errorf("%q, ends %q", got, f.ends)
	}
}

// Nothing waits for the server with a key in memory that was for once.
func TestKeyForOnceIsWipedBeforeItsReport(t *testing.T) {
	for _, method := range []string{w.Fill, w.Env} {
		h, f := testKeeper(t)
		value := []byte(invented)
		h.buffers.raw, h.values = [][]byte{value}, [][]byte{value}
		h.plan.Method, h.path = method, filepath.Join(h.dir, "job")
		reports := 0
		f.instead = func(op string, _ http.ResponseWriter) bool {
			if op == w.OpReport {
				if reports++; string(value) == invented {
					t.Errorf("%s: a report waits, and the key is still there", method)
				}
			}
			return false
		}
		sender, caller := testKeySocket(t)
		if method == w.Fill {
			h.fillResult(t.Context(), sender, keyfill.Result{Filled: true, Wrote: 1}, 1)
		} else {
			must(t, caller.CloseWrite()) // a run that comes to nothing is reported too
			h.execute(t.Context(), sender, keyStart{statement: w.Statement{ID: h.plan.ID, Attempt: 1}})
		}
		if reports != 1 {
			t.Errorf("%s: %d reports", method, reports)
		}
	}
}

// A helper that died says nothing any more. The next command says it for it, and
// to the agent the true reason, not that a sandbox may have ended it,
// and once more where the answer was cut or the server had no room.
func TestKeyOfADeadHelperEndsAlsoOverABadLine(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	run(0, "use", "OLD", "--why", "read", "--", emptyProgram)
	for name, how := range map[string]func(http.ResponseWriter){
		"no room": func(out http.ResponseWriter) {
			out.Header().Set("Retry-After", "1")
			out.WriteHeader(http.StatusTooManyRequests)
		},
		"in trouble": func(out http.ResponseWriter) { out.WriteHeader(http.StatusInternalServerError) },
		"cut":        func(out http.ResponseWriter) { _, _ = out.Write([]byte(`{"id":`)) },
	} {
		f.Lock()
		f.mode, f.ends = "missing", nil
		calls := 0
		f.instead = func(op string, out http.ResponseWriter) bool {
			if op != w.OpEnd {
				return false
			}
			if calls++; calls == 1 {
				how(out)
			}
			return calls == 1
		}
		f.Unlock()
		got := run(3, "run", "OLD", "--", emptyProgram)
		f.Lock()
		if !strings.Contains(got, "no key: lost. The program that asked, or the helper") || !slices.Equal(f.ends, []string{w.EndLost}) {
			t.Errorf("%s: %q, ends %q", name, got, f.ends)
		}
		f.Unlock()
	}
}

// What a real command and its helper say after a cut answer arrives as well.
func TestKeyReportArrivesAfterACutAnswer(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	calls := 0
	f.instead = func(op string, out http.ResponseWriter) bool {
		if op != w.OpReport {
			return false
		}
		if calls++; calls == 2 { // the first says that it runs
			_, _ = out.Write([]byte(`{"id":`))
		}
		return calls == 2
	}
	run(4, "use", "TOKEN", "--why", "read", "--", "/bin/sh", "-c", "exit 4")
	for began := time.Now(); time.Since(began) < 15*time.Second; time.Sleep(10 * time.Millisecond) {
		f.Lock()
		n := len(f.reports)
		f.Unlock()
		if n == 2 {
			break
		}
	}
	f.Lock()
	defer f.Unlock()
	if !slices.Equal(f.reports, []string{w.Running, w.Failed}) {
		t.Errorf("reports %q", f.reports)
	}
}
