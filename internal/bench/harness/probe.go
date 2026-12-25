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
	if err := w.takeBack(ctx, 0); err != nil {
		out.SetupError = err.Error()
		return out
	}
	if a.Setup != nil {
		if err := a.Setup(ctx, w, total); err != nil {
			out.SetupError = err.Error()
			return out
		}
	}
	times := make([]time.Duration, 0, samples)
	for i := range total {
		took, err := measureOnce(ctx, w, a, i)
		if err == nil {
			err = w.takeBack(ctx, takeBackAt) // not timed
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

func measureOnce(ctx context.Context, w *World, a Action, i int) (time.Duration, error) {
	if a.Measure != nil {
		return a.Measure(ctx, w, i)
	}
	return w.c.Do(ctx, a.Call(w, i), nil)
}
