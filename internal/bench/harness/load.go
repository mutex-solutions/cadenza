package harness

import (
	"context"
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

const (
	minStepRPS     = 50
	maxStepRPS     = 50000
	bisections     = 3
	maxErrorShare  = 0.01 // a sustained step fails at most 1% of requests
	minAchieved    = 0.95 // and completes at least 95% of the offered rate
	gracefulErrors = 0.10 // under overload, at most 10% of answered requests may fail
	gracefulRate   = 0.80 // and throughput stays at 80% of the sustained rate or more
	// recoveryWindows is how many windows the server gets to be within
	// budget again after the overload. One window can be spoilt by a stall
	// of the machine; a server that does not recover is over in all of them.
	recoveryWindows = 3
)

// P99Limit returns an action's p99 budget on engine, false when it has none.
type P99Limit func(engine, action string) (time.Duration, bool)

// judge is how a step's latency is judged: every action with at least
// minSamples answers must have its p99 within its limit.
type judge struct {
	limit      func(action string) (time.Duration, bool)
	minSamples int
}

// loadTest finds the highest sustained rate, then holds twice that rate and
// checks the server recovers at half of it.
func loadTest(ctx context.Context, w *World, engine string, actions []Action, o Options) *result.Load {
	m := mix(actions)
	j := judge{minSamples: o.MinSamplesP99, limit: func(action string) (time.Duration, bool) { return o.P99Limit(engine, action) }}
	step := func(rate float64, d time.Duration) result.Step {
		time.Sleep(o.StepPause)
		s := holdRate(ctx, w, m, rate, d, j)
		o.logf("  load %.0f rps: achieved %.0f, p99 %.1f ms, errors %d, dropped %d, worst %s (%.2f× budget)%s",
			rate, s.AchievedRPS, s.P99Ms, s.Errors, s.Dropped, s.Worst, s.WorstRatio, stallNote(s.Stalls))
		return s
	}
	return findLoad(ExpectedRPS(m), step, func() bool { return alive(ctx, w) }, o)
}

// findLoad is the search of loadTest: step holds a rate for a time and
// judges it, alive says whether the server still answers.
func findLoad(expected float64, step func(rate float64, d time.Duration) result.Step, alive func() bool, o Options) *result.Load {
	out := &result.Load{ExpectedRPS: expected}
	good, bad := 0.0, 0.0
	for rate := max(minStepRPS, 2*out.ExpectedRPS); rate <= maxStepRPS; rate *= 2 {
		s := step(rate, o.StepDuration)
		out.Steps = append(out.Steps, s)
		if !s.OK {
			bad = rate
			break
		}
		good = rate
	}
	for i := 0; i < bisections && bad > 0 && good > 0; i++ {
		mid := (good + bad) / 2
		s := step(mid, o.StepDuration)
		out.Steps = append(out.Steps, s)
		if s.OK {
			good = mid
		} else {
			bad = mid
		}
	}
	out.MaxSustainedRPS = good
	if good == 0 {
		return out
	}
	out.Overload = step(2*good, o.OverloadDuration)
	out.Graceful = graceful(out.Overload, good) && alive()
	for !out.Recovered && out.RecoveryWindows < recoveryWindows {
		out.Recovery = step(good/2, o.RecoveryDuration)
		out.Recovered = out.Recovery.OK
		out.RecoveryWindows++
	}
	return out
}

// graceful judges a step at twice the sustained rate: the server may be slow
// and the generator may give up on requests it cannot even send (Dropped),
// but the server must not fail requests or collapse in throughput.
func graceful(s result.Step, sustained float64) bool {
	answered := s.Requests - s.Dropped
	return float64(s.Errors) <= gracefulErrors*float64(answered) && s.AchievedRPS >= gracefulRate*sustained
}

// holdRate offers rate requests per second for d and judges the step.
func holdRate(ctx context.Context, w *World, m []Action, rate float64, d time.Duration, j judge) result.Step {
	l := newOpenLoop(w, m)
	watch := watchStalls()
	sent, elapsed := l.run(ctx, rate, d)
	per, all := l.summary()
	done, errs, dropped := l.counts()
	s := result.Step{OfferedRPS: rate, AchievedRPS: float64(done-errs-dropped) / elapsed.Seconds(), Requests: sent,
		Errors: errs, Dropped: dropped, P99Ms: all.P99, Stalls: watch.done(l, all.Max)}
	for name, sm := range per {
		budget, ok := j.limit(name)
		if !ok || sm.N < j.minSamples {
			continue
		}
		if ratio := sm.P99 / (float64(budget) / float64(time.Millisecond)); ratio > s.WorstRatio {
			s.Worst, s.WorstRatio = name, ratio
		}
	}
	s.OK = float64(errs) <= maxErrorShare*float64(sent) && dropped == 0 && s.AchievedRPS >= minAchieved*rate && s.WorstRatio <= 1
	return s
}

func alive(ctx context.Context, w *World) bool {
	req, err := http.NewRequestWithContext(ctx, "GET", w.c.base+"/healthz", nil)
	if err != nil {
		return false
	}
	res, err := w.c.http.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}
