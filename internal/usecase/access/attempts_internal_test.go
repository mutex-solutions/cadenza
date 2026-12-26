package access

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A flood of new keys must not reset the counters already tracked.
func TestAttemptsFloodDoesNotWipeCounters(t *testing.T) {
	clk := kernel.NewFakeClock(time.Unix(1000, 0))
	a := newAttempts(clk)
	a.take("victim", maxTracked)
	a.take("victim", maxTracked)
	for i := 0; i < maxTracked+50; i++ {
		a.take(fmt.Sprintf("flood-%d", i), maxTracked)
	}
	if a.current("victim").n < 2 {
		t.Fatal("a flood of new keys wiped an active counter")
	}
}

// The same for sign-in backoffs: a flood of failures from elsewhere must
// not clear an active backoff.
func TestFailureFloodDoesNotWipeBackoffs(t *testing.T) {
	clk := kernel.NewFakeClock(time.Unix(1000, 0))
	a := newAttempts(clk)
	for range 3 {
		a.fail("victim")
	}
	for i := 0; i < maxTracked+50; i++ {
		a.fail(fmt.Sprintf("flood-%d", i))
	}
	if a.waiting("victim") == 0 {
		t.Fatal("a flood of new failures wiped an active backoff")
	}
}

// Once the table is full, new keys are still counted: the oldest entry is
// evicted instead of the flood guard failing open.
func TestAttemptsFloodStillCountsNewKeys(t *testing.T) {
	clk := kernel.NewFakeClock(time.Unix(1000, 0))
	a := newAttempts(clk)
	for i := 0; i < maxTracked; i++ {
		a.take(fmt.Sprintf("flood-%05d", i), maxTracked)
	}
	a.take("new", maxTracked)
	if a.current("new").n < 1 {
		t.Fatal("a new key was not counted after the table filled")
	}
	for i := 0; i < maxTracked; i++ {
		a.fail(fmt.Sprintf("flood-%05d", i))
	}
	for range 3 {
		a.fail("new")
	}
	if a.waiting("new") == 0 {
		t.Fatal("a new failure key was not backed off after the table filled")
	}
}

// The table never holds more than maxTracked windows, and a key that keeps
// restarting its window leaves no stale entries behind for long.
func TestAttemptsStayBounded(t *testing.T) {
	clk := kernel.NewFakeClock(time.Unix(1000, 0))
	a := newAttempts(clk)
	for i := 0; i < 3*maxTracked; i++ {
		a.take(fmt.Sprintf("flood-%d", i), maxTracked)
		if len(a.seen) > maxTracked {
			t.Fatalf("tracked %d windows", len(a.seen))
		}
	}
	if len(a.order) > 2*maxTracked+1 || len(a.single) > maxTracked {
		t.Fatalf("the stamp lists kept %d and %d entries for %d windows", len(a.order), len(a.single), len(a.seen))
	}
	for range 50 {
		clk.Advance(attemptWindow)
		a.take("again", maxTracked)
	}
	if len(a.seen) != 1 || len(a.order) != 1 || len(a.single) != 1 {
		t.Fatalf("after the flood expired: %d windows, %d in order, %d single", len(a.seen), len(a.order), len(a.single))
	}
}
