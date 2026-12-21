package budget

import (
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

// Check returns every budget and health failure in one run, as sentences.
func Check(r result.Run) []string {
	var out []string
	if r.BinaryBytes > MaxBinaryBytes {
		out = append(out, fmt.Sprintf("server binary is %.1f MB, over the %d MB budget", mb(r.BinaryBytes), MaxBinaryBytes>>20))
	}
	if r.ImageBytes > MaxImageBytes {
		out = append(out, fmt.Sprintf("server image is %.1f MB, over the %d MB budget", mb(r.ImageBytes), MaxImageBytes>>20))
	}
	for _, e := range r.Engines {
		for _, msg := range checkEngine(e) {
			out = append(out, e.Name+": "+msg)
		}
	}
	return out
}

func checkEngine(e result.Engine) []string {
	var out []string
	for _, a := range e.Actions {
		out = append(out, checkAction(e.Name, a)...)
	}
	for _, g := range e.Growth {
		if g.Grew() {
			out = append(out, fmt.Sprintf("%s makes %.1f queries per call on %d artifacts but %.1f on %d: it grows with the library",
				g.Action, g.Small, g.SmallLibrary, g.Large, e.Dataset.Artifacts))
		}
	}
	out = append(out, checkHealth(e.Health)...)
	out = append(out, checkLoad(e.Name, e.Load)...)
	if e.Soak != nil && e.Soak.Degraded {
		out = append(out, fmt.Sprintf("the soak at %.0f requests/s fell behind (requests piled up; p99 %.0f ms): the server slows down over time",
			e.Soak.RPS, e.Soak.Latency.P99))
	}
	if e.Soak != nil && e.Soak.Leak {
		out = append(out, fmt.Sprintf("memory leak: the heap grew %.0f bytes per request over the soak (R² %.2f), over %d",
			e.Soak.BytesPerRequest, e.Soak.Fit.R2, LeakBytesPerRequest))
	}
	return out
}

// Quantiles names the budgeted quantiles, in report order.
var Quantiles = []struct {
	Name   string
	Of     func(stats.Summary) float64
	Budget func(Latency) time.Duration
}{
	{"p50", func(s stats.Summary) float64 { return s.P50 }, func(l Latency) time.Duration { return l.P50 }},
	{"p95", func(s stats.Summary) float64 { return s.P95 }, func(l Latency) time.Duration { return l.P95 }},
	{"p99", func(s stats.Summary) float64 { return s.P99 }, func(l Latency) time.Duration { return l.P99 }},
}

func checkAction(engine string, a result.Action) []string {
	switch {
	case a.SetupError != "":
		return []string{fmt.Sprintf("%s was not measured: its setup failed: %s", a.Name, a.SetupError)}
	case a.Skipped != "":
		return nil
	case a.Latency.N == 0:
		return []string{fmt.Sprintf("%s has no successful call (%d failed: %s)", a.Name, a.Errors, a.FirstError)}
	}
	var out []string
	if a.Errors > 0 && !tolerated(a) {
		out = append(out, fmt.Sprintf("%s failed %d of %d calls: %s", a.Name, a.Errors, a.Errors+a.Latency.N, a.FirstError))
	}
	b, ok := For(engine, a.Name)
	if !ok {
		return append(out, fmt.Sprintf("%s has no budget; add one in internal/bench/budget", a.Name))
	}
	for _, q := range Quantiles {
		got, limit := q.Of(a.Latency), Millis(q.Budget(b))
		if got > limit {
			out = append(out, fmt.Sprintf("%s %s is %.2f ms, over the %.2f ms budget", a.Name, q.Name, got, limit))
		}
	}
	return out
}

// KnownIssueMaxShare is the share of failed calls tolerated for an action
// with a known issue; more means it is broken beyond the known defect.
const KnownIssueMaxShare = 0.01

// tolerated reports whether an action's errors are within its known issue.
func tolerated(a result.Action) bool {
	return a.KnownIssue != "" && float64(a.Errors) <= KnownIssueMaxShare*float64(a.Errors+a.Latency.N)
}

func checkHealth(h result.Health) []string {
	var out []string
	if !h.Settled {
		out = append(out, fmt.Sprintf("after load, goroutines %d (baseline %d) or database connections %d (baseline %d) did not settle",
			h.GoroutinesAfter, h.GoroutinesBaseline, h.ConnsAfter, h.ConnsBaseline))
	}
	if h.StartupMs > Millis(MaxStartup) {
		out = append(out, fmt.Sprintf("startup took %.0f ms, over the %v budget", h.StartupMs, MaxStartup))
	}
	return out
}

func checkLoad(engine string, l *result.Load) []string {
	if l == nil {
		return nil
	}
	var out []string
	if least := MinSustainedRPS[engine]; l.MaxSustainedRPS < least {
		out = append(out, fmt.Sprintf("sustains %.0f requests/s within budget, under the %.0f minimum", l.MaxSustainedRPS, least))
	}
	if l.MaxSustainedRPS > 0 && !l.Graceful {
		out = append(out, fmt.Sprintf("at twice the sustained rate (%.0f/s) it did not degrade gracefully: %d errors, %.0f/s achieved",
			l.Overload.OfferedRPS, l.Overload.Errors, l.Overload.AchievedRPS))
	}
	if l.MaxSustainedRPS > 0 && !l.Recovered {
		out = append(out, fmt.Sprintf("did not recover after overload: in %d windows at %.0f/s the worst action (%s) was last at %.2f× its p99 budget",
			l.RecoveryWindows, l.Recovery.OfferedRPS, l.Recovery.Worst, l.Recovery.WorstRatio))
	}
	return out
}

// Millis converts a duration to milliseconds.
func Millis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func mb(b int64) float64 { return float64(b) / (1 << 20) }
