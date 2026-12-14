package compare

import (
	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

// Fold combines repeated runs into one: each latency quantile is the median
// over runs (robust to one noisy run), errors add up, a health check passes
// when most runs pass it, and one-off measurements (query growth, load, soak,
// sizes) come from whichever run made them.
func Fold(runs []result.Run) result.Run {
	if len(runs) == 0 {
		return result.Run{Schema: result.Schema}
	}
	out := runs[0]
	out.Engines = nil
	for _, r := range runs {
		out.BinaryBytes = max(out.BinaryBytes, r.BinaryBytes)
		out.ImageBytes = max(out.ImageBytes, r.ImageBytes)
	}
	for _, first := range runs[0].Engines {
		out.Engines = append(out.Engines, foldEngine(first, engines(runs, first.Name)))
	}
	return out
}

func engines(runs []result.Run, name string) []result.Engine {
	var out []result.Engine
	for _, r := range runs {
		for _, e := range r.Engines {
			if e.Name == name {
				out = append(out, e)
			}
		}
	}
	return out
}

func foldEngine(first result.Engine, all []result.Engine) result.Engine {
	e := first
	e.Actions = nil
	for _, a := range first.Actions {
		e.Actions = append(e.Actions, foldAction(a, all))
	}
	var startup []float64
	settled := 0
	for _, x := range all {
		startup = append(startup, x.Health.StartupMs)
		if x.Health.Settled {
			settled++
		}
		if len(e.Growth) == 0 {
			e.Growth = x.Growth
		}
		if e.Load == nil {
			e.Load = x.Load
		}
		if e.Soak == nil {
			e.Soak = x.Soak
		}
	}
	e.Health.StartupMs = stats.Median(startup)
	e.Health.Settled = 2*settled > len(all)
	return e
}

func foldAction(first result.Action, all []result.Engine) result.Action {
	out := first
	out.Errors, out.Latency.N = 0, 0
	var p50, p95, p99, mean, mx []float64
	for _, e := range all {
		a, ok := e.Find(first.Name)
		if !ok || a.Skipped != "" {
			continue
		}
		if out.SetupError == "" {
			out.SetupError = a.SetupError
		}
		out.Errors += a.Errors
		if out.FirstError == "" {
			out.FirstError = a.FirstError
		}
		out.Latency.N += a.Latency.N
		p50, p95, p99 = append(p50, a.Latency.P50), append(p95, a.Latency.P95), append(p99, a.Latency.P99)
		mean, mx = append(mean, a.Latency.Mean), append(mx, a.Latency.Max)
	}
	if len(p50) > 0 {
		out.Latency.P50, out.Latency.P95, out.Latency.P99 = stats.Median(p50), stats.Median(p95), stats.Median(p99)
		out.Latency.Mean, out.Latency.Max = stats.Median(mean), stats.Median(mx)
	}
	return out
}
