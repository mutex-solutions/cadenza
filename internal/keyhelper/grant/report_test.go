package grant_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

func times(told []said) (out []time.Duration) {
	for _, s := range told {
		out = append(out, s.At)
	}
	return out
}

// A lost end is sent again with the same words after 1, 2 and 4 seconds, then
// every 30, and no longer than a minute after the deadline.
func TestAnEndIsSentUntilItArrives(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.server = func(context.Context, int) error { return errDown }
		c := w.connect()
		asked := c.mustAsk()
		c.waiting(asked.ID)
		c.do("end", asked.ID)
		time.Sleep(time.Hour)
		told := w.ends()
		const s = time.Second
		if got, want := times(told)[:6], []time.Duration{0, 1 * s, 3 * s, 7 * s, 37 * s, 67 * s}; !slices.Equal(got, want) {
			t.Errorf("sent after %v, want %v", got, want)
		}
		if last := told[len(told)-1].At; last < 630*s || last > 660*s {
			t.Errorf("last sent after %v, want the last within the minute after the deadline", last)
		}
		for _, x := range told {
			if x.At = 0; x != (said{ID: asked.ID, Reason: "exit"}) {
				t.Errorf("told %+v", x)
			}
		}
	})
}

// The computer slept past the bound between two calls: the server has closed
// the request by itself, so nothing is sent any more.
func TestNoEndIsSentAgainAfterALongSleep(t *testing.T) {
	each(t, map[string]struct {
		slept time.Duration
		tries int
	}{"past the bound": {11 * time.Minute, 1}, "a short one": {time.Minute, 2}}, func(t *testing.T, w *world, x struct {
		slept time.Duration
		tries int
	}) {
		w.server = func(_ context.Context, n int) error {
			if n > 1 {
				return nil
			}
			return errDown
		}
		c := w.connect()
		c.do("end", c.mustAsk().ID)
		synctest.Wait()
		w.clock.add(x.slept, x.slept)
		time.Sleep(time.Hour)
		if n := len(w.ends()); n != x.tries {
			t.Errorf("sent %d times, want %d", n, x.tries)
		}
	})
}

// The bound goes by the clock nobody can set: a clock set back doesn't keep
// the report, one set ahead doesn't drop it.
func TestReportingEndsAlsoWhenTheClockWasSet(t *testing.T) {
	each(t, map[string]time.Duration{"ahead": 24 * time.Hour, "back": -24 * time.Hour}, func(t *testing.T, w *world, by time.Duration) {
		w.server = func(_ context.Context, n int) error { return errDown }
		w.connect().mustAsk()
		w.clock.add(by, 0)
		time.Sleep(time.Hour)
		told := w.ends()
		if len(told) < 10 || told[0].Reason != "clock" || told[len(told)-1].At > 661*time.Second {
			t.Errorf("told %d times, the last after %v", len(told), told[len(told)-1].At)
		}
	})
}

// Before the program waits, its ask may still be on the way: a server that
// doesn't know the request yet is told again. After that, not known is final.
func TestAnEndThatOvertakesTheAsk(t *testing.T) {
	each(t, map[string]struct {
		waits bool
		tries int
	}{"before wait": {false, 3}, "after wait": {true, 1}}, func(t *testing.T, w *world, x struct {
		waits bool
		tries int
	}) {
		w.server = func(_ context.Context, n int) error {
			if n < 3 {
				return fmt.Errorf("the server: %w", keyhelper.ErrGone)
			}
			return nil
		}
		c := w.connect()
		asked := c.mustAsk()
		if x.waits {
			c.waiting(asked.ID)
		}
		c.do("end", asked.ID)
		time.Sleep(time.Hour)
		if n := len(w.ends()); n != x.tries {
			t.Errorf("told %d times, want %d", n, x.tries)
		}
	})
}

// A server that takes the call and never answers is asked again too.
func TestAReportThatHangsIsGivenUp(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.server = func(ctx context.Context, n int) error {
			if n > 1 {
				return nil
			}
			<-ctx.Done()
			return ctx.Err()
		}
		c := w.connect()
		c.do("end", c.mustAsk().ID)
		time.Sleep(12 * time.Second)
		w.wantEnds("exit", "exit")
	})
}

// Eight ends may wait for the server. Then nobody asks until one is through.
func TestEightEndsWait(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.server = func(context.Context, int) error { return errDown }
		for i := range 8 {
			c := w.connect()
			r := c.ask()
			if !r.OK {
				t.Fatalf("ask %d: %+v", i+1, r)
			}
			c.do("end", r.ID)
		}
		wantWhy(t, "a ninth", w.connect().ask(), false, "busy")
		synctest.Wait()
		w.mu.Lock()
		first := true
		w.server = func(context.Context, int) error {
			w.mu.Lock()
			defer w.mu.Unlock()
			if first {
				first = false
				return nil
			}
			return errDown
		}
		w.mu.Unlock()
		time.Sleep(time.Second)
		synctest.Wait()
		c := w.connect()
		c.do("end", c.mustAsk().ID)
		wantWhy(t, "one more again", w.connect().ask(), false, "busy")
		time.Sleep(time.Hour) // the server closed them all by itself
		w.wantFree()
	})
}

// A report that arrived leaves room at once, so no number of requests fills it.
func TestReportsThatArriveTakeNoRoom(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		c := w.connect()
		for range 20 {
			c.do("end", c.mustAsk().ID)
			synctest.Wait()
		}
		if n := len(w.ends()); n != 20 {
			t.Errorf("%d ends", n)
		}
	})
}
