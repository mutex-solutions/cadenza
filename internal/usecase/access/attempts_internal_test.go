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
	if !a.waiting("victim") {
		t.Fatal("a flood of new failures wiped an active backoff")
	}
}
