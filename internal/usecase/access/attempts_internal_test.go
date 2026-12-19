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
	a.add("victim")
	a.add("victim")
	for i := 0; i < maxTracked+50; i++ {
		a.add(fmt.Sprintf("flood-%d", i))
	}
	if !a.over("victim", 2) {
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
		a.add(fmt.Sprintf("flood-%05d", i))
	}
	a.add("new")
	if !a.over("new", 1) {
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
