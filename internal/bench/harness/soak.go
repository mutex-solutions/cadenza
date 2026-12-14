package harness

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

// Leak detection settings.
const (
	soakWarmup = 0.25 // share of the first samples left out (caches filling)
	leakMinR2  = 0.5  // growth must be steady, not one jump, to count as a leak
	leakMinN   = 5    // samples after warm-up needed to judge
)

// soak holds rate for d, sampling the live heap every interval, and fits
// heap size against requests done to find growth per request.
func soak(ctx context.Context, w *World, actions []Action, rate float64, o Options) *result.Soak {
	l := newOpenLoop(w, mix(actions))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	finished := make(chan time.Duration, 1)
	var sent int
	go func() {
		var took time.Duration
		sent, took = l.run(ctx, rate, o.SoakDuration)
		finished <- took
	}()
	var samples []result.HeapSample
	t := time.NewTicker(o.SoakInterval)
	defer t.Stop()
	var took time.Duration
	for took == 0 {
		select {
		case took = <-finished:
		case <-t.C:
			done, _, _ := l.counts()
			samples = append(samples, result.HeapSample{Requests: done, HeapMB: heapMB()})
		}
	}
	_, all := l.summary()
	out := &result.Soak{Seconds: took.Seconds(), RPS: rate, Requests: sent, Samples: samples, Latency: all}
	out.Fit, out.Leak = detectLeak(samples, o.LeakBytesPerRequest)
	out.BytesPerRequest = out.Fit.Slope
	if len(samples) > 0 {
		out.HeapStartMB, out.HeapEndMB = samples[0].HeapMB, samples[len(samples)-1].HeapMB
	}
	return out
}

// detectLeak fits heap bytes against requests over the samples after warm-up
// and reports a leak when the heap grows by more than limit bytes per
// request, steadily.
func detectLeak(samples []result.HeapSample, limit float64) (stats.Fit, bool) {
	skip := int(float64(len(samples)) * soakWarmup)
	rest := samples[skip:]
	if len(rest) < leakMinN {
		return stats.Fit{}, false
	}
	x := make([]float64, len(rest))
	y := make([]float64, len(rest))
	for i, s := range rest {
		x[i] = float64(s.Requests)
		y[i] = s.HeapMB * (1 << 20)
	}
	f := stats.LinearFit(x, y)
	return f, f.Slope > limit && f.R2 >= leakMinR2
}
