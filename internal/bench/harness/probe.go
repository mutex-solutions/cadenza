package harness

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

// warmCalls run before each action's samples and are not recorded.
const warmCalls = 5

// probe measures one action: samples calls one after another, while the
// background load runs.
func probe(ctx context.Context, w *World, a Action, samples int) result.Action {
	out := result.Action{Name: a.Name, Endpoint: a.Endpoint, KnownIssue: a.KnownIssue}
	if a.Rotates && !w.addrs.available(ctx) {
		out.Skipped = SkipNoLoopback
		return out
	}
	samples = a.samples(samples)
	total := warmCalls + samples
	per := total // calls one Setup prepares
	if a.SetupFor > 0 {
		per = min(a.SetupFor, total)
	}
	times := make([]time.Duration, 0, samples)
	for i := range total {
		if i%per == 0 {
			if err := setUp(ctx, w, a, min(per, total-i)); err != nil {
				out.SetupError = err.Error()
				break // what was measured so far stays in the result
			}
		}
		took, err := measureOnce(ctx, w, a, i)
		// Not timed, and also after a failed call: its question may still be open.
		if left := w.takeBack(ctx, takeBackAt); err == nil {
			err = left
		}
		if i < warmCalls {
			continue
		}
		if err != nil {
			out.Errors++
			if out.FirstError == "" {
				out.FirstError = err.Error()
			}
			continue
		}
		times = append(times, took)
	}
	out.Latency = stats.Summarize(times)
	return out
}

// setUp takes back what earlier calls left open, also failed ones, and
// runs the action's setup for its next n calls.
func setUp(ctx context.Context, w *World, a Action, n int) error {
	if err := w.takeBack(ctx, 0); err != nil || a.Setup == nil {
		return err
	}
	return a.Setup(ctx, w, n)
}

func measureOnce(ctx context.Context, w *World, a Action, i int) (time.Duration, error) {
	if a.Measure != nil {
		return a.Measure(ctx, w, i)
	}
	return w.c.Do(ctx, a.Call(w, i), nil)
}
