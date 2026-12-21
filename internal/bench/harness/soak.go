package harness

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

const (
	soakWarmup = 0.25 // share of the first samples left out (caches filling)
	leakMinR2  = 0.5  // growth must be steady, not one jump, to count as a leak
	leakMinN   = 5    // samples after warm-up needed to judge
	// backlogged: with more requests than this waiting, the heap holds their
	// buffers; such samples say nothing about leaks and are left out.
	backlogged    = 64
	degradedShare = 0.2 // more backlogged samples than this: the soak degraded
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
	watch := watchStalls()
	var samples []result.HeapSample
	t := time.NewTicker(o.SoakInterval)
	defer t.Stop()
	var took time.Duration
	for took == 0 {
		select {
		case took = <-finished:
		case <-t.C:
			done, _, _ := l.counts()
			samples = append(samples, result.HeapSample{Requests: done, InFlight: int(l.inFlight.Load()), HeapMB: heapMB()})
		}
	}
	_, all := l.summary()
	out := &result.Soak{Seconds: took.Seconds(), RPS: rate, Requests: sent, Samples: samples, Latency: all,
		Stalls: watch.done(l, all.Max)}
	out.Fit, out.Leak, out.Degraded = detectLeak(samples, o.LeakBytesPerRequest)
	out.BytesPerRequest = out.Fit.Slope
	if len(samples) > 0 {
		out.HeapStartMB, out.HeapEndMB = samples[0].HeapMB, samples[len(samples)-1].HeapMB
	}
	return out
}

// detectLeak fits heap bytes against requests over the samples after
// warm-up, leaving out samples taken while requests piled up, and reports a
// leak when the heap grows by more than limit bytes per request, steadily.
// It also reports whether the soak degraded (too many backlogged samples).
func detectLeak(samples []result.HeapSample, limit float64) (fit stats.Fit, leak, degraded bool) {
	rest := samples[int(float64(len(samples))*soakWarmup):]
	var x, y []float64
	for _, s := range rest {
		if s.InFlight > backlogged {
			continue
		}
		x = append(x, float64(s.Requests))
		y = append(y, s.HeapMB*(1<<20))
	}
	degraded = float64(len(rest)-len(x)) > degradedShare*float64(len(rest))
	if len(x) < leakMinN {
		return stats.Fit{}, false, degraded
	}
	fit = stats.LinearFit(x, y)
	return fit, fit.Slope > limit && fit.R2 >= leakMinR2, degraded
}
