package compare

import (
	"fmt"
	"sort"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

// TailThreshold is how far a nightly full-tier p99 must move to fail. The
// full tier calls each action 1,000 times, so its p99 rests on ten calls,
// but each night runs on a different runner: it fails only when tonight is
// outside every recent night and well above their median.
var TailThreshold = Threshold{Relative: 0.5, AbsoluteMs: 2, Gates: true}

// TailNights is how many previous nights the tail is compared with.
const TailNights = 7

// tailRegressions compares the p99 of tonight's run with the previous
// nights' runs (history), per engine and action. A regression is tonight's
// p99 above the highest previous p99, and at least TailThreshold above
// their median. Actions with no history are skipped.
func tailRegressions(history []result.Run, tonight result.Run) []string {
	var out []string
	for _, e := range tonight.Engines {
		for _, a := range e.Actions {
			if a.Skipped != "" || a.Latency.N == 0 {
				continue
			}
			prev := values(history, e.Name, a.Name, func(s stats.Summary) float64 { return s.P99 })
			if len(prev) == 0 {
				continue
			}
			sort.Float64s(prev)
			highest, median := prev[len(prev)-1], stats.Median(prev)
			now := a.Latency.P99
			if now > highest && now-median >= TailThreshold.AbsoluteMs && now >= median*(1+TailThreshold.Relative) {
				out = append(out, fmt.Sprintf("%s: %s p99 regressed since the last %d nights: %.2f ms (median %.2f, highest %.2f)",
					e.Name, a.Name, len(prev), now, median, highest))
			}
		}
	}
	return out
}
