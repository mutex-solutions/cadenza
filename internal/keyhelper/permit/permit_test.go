package permit_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/permit"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// clock goes with the test's time. Its sleep passes without any timer.
type clock struct {
	mu         sync.Mutex
	start      time.Time
	day, slept time.Duration
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.day)
}

func (c *clock) Awake() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Since(c.start) + c.slept
}

func (c *clock) move(day, slept time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.day, c.slept = c.day+day, c.slept+slept
}

// server is keytest's, with answers that can change or hang on the way.
type server struct {
	mu    sync.Mutex
	relay keytest.Relay
	hang  chan struct{} // answers wait until it is closed
	deaf  bool          // and don't hear that nobody waits any more
	sent  []time.Time
}

func (s *server) Check(ctx context.Context, id string, uses, status int) (keyhelper.CheckReply, error) {
	s.mu.Lock()
	s.sent = append(s.sent, time.Now())
	hang, deaf := s.hang, s.deaf
	s.mu.Unlock()
	if hang != nil && deaf {
		<-hang
		ctx = context.WithoutCancel(ctx) // the answer was on its way already
	} else if hang != nil {
		select {
		case <-hang:
		case <-ctx.Done():
			return keyhelper.CheckReply{}, ctx.Err()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.relay.Check(ctx, id, uses, status)
}

func (s *server) End(ctx context.Context, id, reason string, uses, status int) error {
	panic("only whoever has the grant reports its end")
}

func (s *server) says(state, result string, sealed ...byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.relay.Reply = keyhelper.CheckReply{State: state, Result: result, Sealed: sealed}
}

func (s *server) fails(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.relay.Err = err
}

// hangs holds back every answer from now on, until the returned func.
func (s *server) hangs() (release func()) {
	hang := make(chan struct{})
	set := func(to chan struct{}) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.hang = to
	}
	set(hang)
	return func() { set(nil); close(hang) }
}

// answersOne lets go what hangs, and holds back what comes after it.
func (s *server) answersOne() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.hang)
	s.hang = make(chan struct{})
}

func (s *server) checks() []time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Time(nil), s.sent...)
}

type watched struct {
	*testing.T
	keyhelper.Permit
	server *server
	clock  *clock
	use    *keytest.Use
	stop   context.CancelFunc
}

// watch runs test beside a loop whose first check was just answered with live
// and the sealed key, unless before changes it.
func watch(t *testing.T, before func(w *watched, g *keyhelper.Grant), test func(w *watched)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		w := &watched{T: t, server: &server{relay: keytest.Relay{ID: "kr_1"}}, clock: &clock{start: time.Now()}, use: &keytest.Use{}, stop: stop}
		w.server.says("live", "", 1, 2, 3)
		now := w.clock.Now()
		g := &keyhelper.Grant{ID: "kr_1", Asked: now, Deadline: now.Add(10 * time.Minute), AskedAwake: w.clock.Awake(), Use: w.use}
		if before != nil {
			before(w, g)
		}
		w.Permit = permit.Watch(ctx, w.server, g, w.clock)
		g.Permit, g.Pass = w.Permit, "set while the loop runs"
		synctest.Wait()
		test(w)
	})
}

func (w *watched) after(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func (w *watched) leased() context.Context {
	w.Helper()
	lease, err := w.Lease()
	if err != nil || lease.Err() != nil || w.Allowed() != nil {
		w.Fatalf("no leave: %v", err)
	}
	return lease
}

func (w *watched) paused(why string, old ...context.Context) {
	w.Helper()
	// First, for Lease cuts what has run out.
	for _, lease := range old {
		if lease.Err() == nil {
			w.Errorf("%s: the work under way goes on", why)
		}
	}
	if lease, err := w.Lease(); err == nil || lease != nil || w.Allowed() == nil {
		w.Errorf("%s: there still is leave", why)
	}
}

func (w *watched) goesOn(why string) {
	w.Helper()
	select {
	case e, ok := <-w.Ended():
		w.Errorf("%s: ended with %+v, %v", why, e, ok)
	default:
	}
}

func (w *watched) endedWith(want keyhelper.Ending) {
	w.Helper()
	select {
	case got := <-w.Ended():
		if got != want {
			w.Errorf("ended with %+v, want %+v", got, want)
		}
	default:
		w.Errorf("not ended, want %+v", want)
		return
	}
	if again, ok := <-w.Ended(); ok {
		w.Errorf("ended twice: %+v", again)
	}
	w.paused("after the end")
	checks := len(w.server.checks())
	w.after(5 * time.Second)
	if more := len(w.server.checks()); more != checks {
		w.Errorf("%d checks after the end", more-checks)
	}
	w.paused("long after the end")
}

func TestSealedAnswerComesOnceAndWithLeave(t *testing.T) {
	watch(t, func(w *watched, _ *keyhelper.Grant) { w.server.says("waiting", "") }, func(w *watched) {
		w.paused("while the person hasn't answered")
		w.server.says("sent", "")
		w.after(time.Second)
		w.paused("before the server handed the answer over")
		w.server.says("live", "", 1, 2, 3)
		w.after(time.Second)
		w.leased()
		if got := <-w.Sealed(); string(got) != "\x01\x02\x03" {
			t.Errorf("sealed: %v", got)
		}
		w.server.says("live", "", 9)
		w.after(time.Second)
		if got, ok := <-w.Sealed(); ok {
			t.Errorf("a second sealed answer: %v", got)
		}
		w.goesOn("in use")
	})
}

func TestTimelyRenewalsKeepOneLease(t *testing.T) {
	watch(t, nil, func(w *watched) {
		first := w.leased()
		for range 300 {
			w.after(time.Second)
			if w.leased() != first {
				t.Fatal("the work was cut though every check was answered")
			}
		}
		checks := w.server.checks()
		for i := 1; i < len(checks); i++ {
			if d := checks[i].Sub(checks[i-1]); d != time.Second {
				t.Fatalf("check %d came after %s", i+1, d)
			}
		}
	})
}

func TestChecksCarryTheCount(t *testing.T) {
	watch(t, nil, func(w *watched) {
		done, err := w.use.Start(t.Context(), w.leased())
		if err != nil {
			t.Fatal(err)
		}
		w.after(time.Second)
		done(200)
		w.after(time.Second)
		w.server.mu.Lock()
		defer w.server.mu.Unlock()
		for i, want := range []keytest.Count{{}, {Uses: 1}, {Uses: 1, Last: 200}} {
			if got := w.server.relay.Told[i]; got != want {
				t.Errorf("check %d says %+v, want %+v", i+1, got, want)
			}
		}
	})
}

// Five pieces of work under way are cut two seconds after the last answered
// check was sent, though the next one hangs. When it is answered at last, only
// new work runs.
func TestHangingCheckCutsTheWorkOnTime(t *testing.T) {
	watch(t, nil, func(w *watched) {
		begin := time.Now()
		old := w.leased()
		cut := make(chan time.Duration, 5)
		for range cap(cut) {
			go func() { <-old.Done(); cut <- time.Since(begin) }()
		}
		release := w.server.hangs()
		w.after(2*time.Second - time.Nanosecond)
		if len(cut) != 0 || w.leased() != old {
			t.Fatal("cut too early")
		}
		w.after(time.Nanosecond)
		if len(cut) != cap(cut) {
			t.Fatalf("%d of %d were cut", len(cut), cap(cut))
		}
		for range cap(cut) {
			if at := <-cut; at != 2*time.Second {
				t.Errorf("cut after %s", at)
			}
		}
		w.paused("no answer")
		w.goesOn("no answer") // the grant waits for the server

		w.after(500 * time.Millisecond) // the check hangs since 1.5 s
		release()
		w.after(0)
		if fresh := w.leased(); fresh == old || old.Err() == nil {
			t.Error("the old lease was revived")
		}
		w.after(3 * time.Second)
		w.leased()
	})
}

// The leave is counted from when the check was sent, not from its answer.
func TestSlowAnswerGivesTheTimeThatIsLeft(t *testing.T) {
	for _, tc := range []struct{ slow, left time.Duration }{
		{1950 * time.Millisecond, 50 * time.Millisecond}, {2 * time.Second, 0}, {4 * time.Second, 0},
	} {
		watch(t, func(w *watched, _ *keyhelper.Grant) { w.server.hangs() }, func(w *watched) {
			w.after(tc.slow)
			w.server.answersOne()
			w.after(0)
			if tc.left == 0 {
				w.paused("a late answer")
				return
			}
			lease := w.leased()
			w.after(tc.left)
			w.paused("the time of a slow answer", lease)
		})
	}
}

// The sealed answer that came too late is not used, and the server has no
// second one.
func TestLatePickupIsLost(t *testing.T) {
	var release func()
	sealed := []byte{1, 2, 3}
	watch(t, func(w *watched, _ *keyhelper.Grant) { w.server.says("live", "", sealed...); release = w.server.hangs() }, func(w *watched) {
		w.after(3 * time.Second)
		release()
		w.after(time.Second)
		select {
		case got := <-w.Sealed():
			t.Errorf("a late answer was handed on: %v", got)
		default:
		}
		if !bytes.Equal(sealed, make([]byte, 3)) {
			t.Errorf("not wiped: %v", sealed)
		}
		w.endedWith(keyhelper.Ending{Reason: "lost"})
	})
}

func TestUnreachableServer(t *testing.T) {
	watch(t, nil, func(w *watched) {
		old := w.leased()
		w.server.fails(errors.New("no route to the server"))
		w.after(2 * time.Second)
		w.paused("no server", old)
		w.after(time.Minute)
		w.paused("no server for long")
		w.goesOn("no server")
		w.server.fails(nil)
		w.after(time.Second)
		if w.leased() == old {
			t.Error("the old lease came back")
		}
	})
}

func TestEndings(t *testing.T) {
	for name, tc := range map[string]struct {
		state, result string
		err           error
		want          keyhelper.Ending
	}{
		"the owner's Stop":   {state: "stopping", want: keyhelper.Ending{Reason: "stop"}},
		"closed":             {state: "closed", result: "replaced", want: keyhelper.Ending{Reason: "replaced", Closed: true}},
		"unknown":            {err: keyhelper.ErrGone, want: keyhelper.Ending{Reason: "gone", Closed: true}},
		"closed by our hand": {state: "closed", result: "exit", want: keyhelper.Ending{Reason: "exit", Closed: true}},
	} {
		t.Run(name, func(t *testing.T) {
			change := func(w *watched) { w.server.says(tc.state, tc.result); w.server.fails(tc.err) }
			watch(t, nil, func(w *watched) { // idle, and with work under way
				lease := w.leased()
				change(w)
				w.after(time.Second)
				w.paused("ended", lease)
				w.endedWith(tc.want)
			})
			watch(t, func(w *watched, _ *keyhelper.Grant) { change(w) }, func(w *watched) { w.endedWith(tc.want) })
		})
	}
}

// Live without the sealed answer: its delivery was lost, or this helper
// started again.
func TestLiveWithoutTheSealedAnswerIsLost(t *testing.T) {
	watch(t, func(w *watched, _ *keyhelper.Grant) { w.server.says("live", "") }, func(w *watched) {
		w.endedWith(keyhelper.Ending{Reason: keywire.EndLost})
	})
}

// Only live gives leave, whatever else comes with an answer.
func TestOtherStatesGiveNoLeave(t *testing.T) {
	for _, state := range []string{"waiting", "sent", "", "LIVE"} {
		watch(t, nil, func(w *watched) {
			old := w.leased()
			w.server.says(state, "", 1)
			w.after(2 * time.Second)
			w.paused(state, old)
			w.goesOn(state)
		})
	}
}

// Neither clock lets the leave go past the deadline.
func TestLeaveEndsAtTheDeadline(t *testing.T) {
	soon := func(w *watched, g *keyhelper.Grant) { g.Deadline = g.Asked.Add(10*time.Second + 550*time.Millisecond) }
	watch(t, soon, func(w *watched) {
		lease := w.leased()
		w.after(10*time.Second + 550*time.Millisecond - time.Nanosecond)
		if w.leased() != lease {
			t.Error("cut before the deadline")
		}
		w.after(time.Nanosecond)
		if lease.Err() == nil {
			t.Error("the work goes on after the deadline")
		}
		w.after(5 * time.Second)
		w.paused("after the deadline", lease)
	})
	for name, move := range map[string][2]time.Duration{
		"the day set forward":                    {time.Minute, 0},
		"the day set back, and time passed":      {-time.Hour, time.Minute},
		"asleep":                                 {time.Minute, time.Minute},
		"the clock that counts sleep went alone": {0, time.Minute},
	} {
		watch(t, soon, func(w *watched) {
			lease := w.leased()
			w.clock.move(move[0], move[1])
			w.paused(name) // also before any timer
			w.after(100 * time.Millisecond)
			w.paused(name, lease)
			w.after(3 * time.Second)
			w.paused(name)
		})
	}
}

// Timers stand still while the computer sleeps. The work is cut as it wakes,
// and nothing sent before the sleep counts.
func TestSleepEndsTheLease(t *testing.T) {
	watch(t, nil, func(w *watched) {
		old := w.leased()
		w.server.hangs()
		w.clock.move(3*time.Second, 3*time.Second)
		w.after(100 * time.Millisecond)
		if old.Err() == nil {
			t.Error("the work goes on after a sleep")
		}
		w.paused("after a sleep")
	})
}

// A lease that ran out is not continued by an answer that comes before anybody
// looked at the clock: the check of the first second is answered at 2.22, and
// the leave there was ended at 2.
func TestRenewalLooksAtTheClockFirst(t *testing.T) {
	watch(t, nil, func(w *watched) {
		old := w.leased()
		w.server.hangs()
		w.after(1010 * time.Millisecond)
		w.clock.move(1200*time.Millisecond, 1200*time.Millisecond)
		w.after(10 * time.Millisecond)
		w.server.answersOne()
		w.after(0)
		if fresh := w.leased(); fresh == old || old.Err() == nil {
			t.Error("a lease that had run out was continued")
		}
	})
}

// Whoever hears of the end finds the work cut already.
func TestWorkIsCutBeforeTheEndIsTold(t *testing.T) {
	for range 300 {
		watch(t, nil, func(w *watched) {
			lease := w.leased()
			w.server.says("stopping", "")
			<-w.Ended()
			if lease.Err() == nil {
				t.Fatal("the end was told while the work went on")
			}
		})
	}
}

// Ending the grant cuts the work even if a check never comes back.
func TestCancelWaitsForNoCheck(t *testing.T) {
	watch(t, func(w *watched, _ *keyhelper.Grant) { w.server.deaf = true }, func(w *watched) {
		lease := w.leased()
		release := w.server.hangs()
		w.after(1500 * time.Millisecond)
		w.stop()
		w.paused("cancelled", lease)
		release()
	})
}

// What a check brings after the grant was ended is wiped, not handed on.
func TestAnswerAfterTheCancelGivesNothing(t *testing.T) {
	for _, state := range []string{"live", "stopping", "closed"} {
		var release func()
		watch(t, func(w *watched, _ *keyhelper.Grant) { w.server.deaf = true; release = w.server.hangs() }, func(w *watched) {
			sealed := []byte{1, 2, 3}
			w.server.says(state, "", sealed...)
			w.stop()
			release()
			w.after(0)
			select {
			case got, ok := <-w.Sealed():
				t.Errorf("%s: a sealed answer after the cancel: %v, %v", state, got, ok)
			default:
			}
			if !bytes.Equal(sealed, make([]byte, 3)) {
				t.Errorf("%s: not wiped: %v", state, sealed)
			}
			w.goesOn(state + " after the cancel")
			w.paused(state + " after the cancel")
		})
	}
}

// Whoever ends the grant ends the loop, also while a check hangs. It says
// nothing then: the reason is known there.
func TestCancelStopsTheLoop(t *testing.T) {
	for _, hang := range []bool{false, true} {
		watch(t, nil, func(w *watched) {
			lease := w.leased()
			if hang {
				w.server.hangs()
				w.after(1500 * time.Millisecond)
			}
			checks := len(w.server.checks())
			w.stop()
			w.after(0)
			w.paused("cancelled", lease)
			w.after(10 * time.Second)
			if more := len(w.server.checks()); more != checks {
				t.Errorf("%d checks after the cancel", more-checks)
			}
			w.paused("cancelled")
			w.goesOn("cancelled")
		})
	}
}

// Many look at the permit while it is renewed, paused and ended.
func TestPermitIsSafeForMany(t *testing.T) {
	watch(t, nil, func(w *watched) {
		var all sync.WaitGroup
		for range 8 {
			all.Go(func() {
				for range 400 {
					if lease, err := w.Lease(); err == nil {
						_ = lease.Err()
					}
					_ = w.Allowed()
					time.Sleep(25 * time.Millisecond)
				}
			})
		}
		w.after(3 * time.Second)
		release := w.server.hangs()
		w.after(3 * time.Second)
		release()
		w.after(2 * time.Second)
		w.server.says("stopping", "")
		all.Wait()
		w.endedWith(keyhelper.Ending{Reason: "stop"})
	})
}
