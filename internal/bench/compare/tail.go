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
// nights' runs (history), per engine and action. Runners differ up to 2x in
// speed from night to night, and a stalled runner (a Postgres checkpoint, a
// noisy neighbour) lifts the p99 of many actions for one night only. So
// each night's p99 is first divided by its runner's speed (runnerSpeed),
// and an action fails only when both tonight and the latest previous night
// stand out: above every night before them and TailThreshold above their
// median. Tonight alone is a watch line, not a failure. A slowdown that
// moves every action's p50 is left to the quick tier, which gates p50 and
// p95 on every pull request on one runner.
func tailRegressions(history []result.Run, tonight result.Run) (failures, watch []string) {
	nights := append([]result.Run(nil), history...)
	sort.SliceStable(nights, func(i, j int) bool { return nights[i].Started < nights[j].Started })
	all := append(nights, tonight)
	for _, e := range tonight.Engines {
		speed := runnerSpeed(all, e.Name)
		for _, a := range e.Actions {
			if a.Skipped != "" || a.Latency.N == 0 {
				continue
			}
			p99s := scaledP99s(all, speed, e, a)
			if len(p99s) < 2 {
				continue
			}
			now, before := p99s[len(p99s)-1], p99s[:len(p99s)-1]
			highest, median, up := standsOut(now, before)
			if !up {
				continue
			}
			last, earlier := before[len(before)-1], before[:len(before)-1]
			if _, _, lastUp := standsOut(last, earlier); lastUp && len(earlier) > 0 {
				failures = append(failures, fmt.Sprintf("%s: %s p99 regressed since the last %d nights, two nights running: "+
					"%.2f ms (median %.2f, highest %.2f; runner speed ×%.2f)",
					e.Name, a.Name, len(before), a.Latency.P99, median, highest, speed[len(speed)-1]))
				continue
			}
			watch = append(watch, fmt.Sprintf("%s: %s p99 is above the last %d nights tonight only: %.2f ms "+
				"(median %.2f, highest %.2f; runner speed ×%.2f); it fails if the next night is too",
				e.Name, a.Name, len(before), a.Latency.P99, median, highest, speed[len(speed)-1]))
		}
	}
	return failures, watch
}

// standsOut reports whether p99 is above every one of before and
// TailThreshold above their median, with that highest and median.
func standsOut(p99 float64, before []float64) (highest, median float64, up bool) {
	if len(before) == 0 {
		return 0, 0, false
	}
	s := append([]float64(nil), before...)
	sort.Float64s(s)
	highest, median = s[len(s)-1], stats.Median(s)
	up = p99 > highest && p99-median >= TailThreshold.AbsoluteMs && p99 >= median*(1+TailThreshold.Relative)
	return highest, median, up
}

// scaledP99s are an action's p99 in each run that has it, divided by that
// run's speed, oldest first. Runs on another library are left out (alike).
func scaledP99s(runs []result.Run, speed []float64, e result.Engine, a result.Action) []float64 {
	var out []float64
	for i, r := range runs {
		if !alike(r, e, a) {
			continue
		}
		v := values([]result.Run{r}, e.Name, a.Name, func(s stats.Summary) float64 { return s.P99 })
		if len(v) == 0 {
			continue
		}
		out = append(out, v[0]/speed[i])
	}
	return out
}

// runnerSpeed is how slow each run's runner was on an engine, relative to
// the runs together: the median over actions of the action's p50 in that
// run divided by its median p50 over all runs. 1 is typical, 1.4 is a
// runner 40% slower; 1 when the run has no comparable actions.
func runnerSpeed(runs []result.Run, engine string) []float64 {
	speed := make([]float64, len(runs))
	medians := map[string]float64{}
	for i, r := range runs {
		var ratios []float64
		for _, e := range r.Engines {
			if e.Name != engine {
				continue
			}
			for _, a := range e.Actions {
				m, ok := medians[a.Name]
				if !ok {
					// A single night compared with itself always gives 1.
					p50s := values(runs, engine, a.Name, func(s stats.Summary) float64 { return s.P50 })
					if len(p50s) > 1 {
						m = stats.Median(p50s)
					}
					medians[a.Name] = m
				}
				if a.Skipped == "" && a.Latency.N > 0 && m > 0 {
					ratios = append(ratios, a.Latency.P50/m)
				}
			}
		}
		speed[i] = 1
		if len(ratios) > 0 && stats.Median(ratios) > 0 {
			speed[i] = stats.Median(ratios)
		}
	}
	return speed
}
