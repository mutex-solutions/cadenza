package harness

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// The load test ramps, bisects, overloads and checks recovery. Only
// the first step is within budget here, so the shape of the search is fixed.
func TestLoadTestFindsTheLastStepWithinBudget(t *testing.T) {
	l := loadWithin(func(step int) bool { return step == 0 })
	first := l.Steps[0].OfferedRPS
	if l.MaxSustainedRPS != first || len(l.Steps) != 2+bisections || l.Overload.OfferedRPS != 2*first || l.Recovery.OfferedRPS != first/2 {
		t.Fatalf("load %+v", l)
	}
	if l.Recovered || l.RecoveryWindows != recoveryWindows || !l.Steps[0].OK || l.Steps[0].Errors != 0 {
		t.Fatalf("judgement wrong: %+v", l)
	}
}

// One window over budget after the overload is not a server that stays
// slow: the next window decides.
func TestRecoveryIsTheFirstWindowWithinBudget(t *testing.T) {
	firstWindow := 2 + bisections + 1 // the steps before it: the ramp, the search and the overload
	l := loadWithin(func(step int) bool { return step == 0 || step > firstWindow })
	if !l.Recovered || l.RecoveryWindows != 2 || !l.Recovery.OK {
		t.Fatalf("recovery %+v after %d windows, recovered %v", l.Recovery, l.RecoveryWindows, l.Recovered)
	}
}

// loadWithin runs the search with steps (counted from 0) that are within
// budget when within says so: no server and no clock, so a stall of the
// machine changes nothing.
func loadWithin(within func(step int) bool) *result.Load {
	n := 0
	step := func(rate float64, _ time.Duration) result.Step {
		s := result.Step{OfferedRPS: rate, AchievedRPS: rate, Requests: 100, OK: within(n)}
		n++
		return s
	}
	return findLoad(1, step, func() bool { return true }, Options{})
}
