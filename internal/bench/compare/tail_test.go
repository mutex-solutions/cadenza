package compare

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// nights makes one full-tier run per p99 of thread-view (library stays 7
// ms), a day apart from first to last.
func nights(p99s ...float64) []result.Run {
	return nightsFrom(1, p99s...)
}

func nightsFrom(day int, p99s ...float64) []result.Run {
	var out []result.Run
	for i, p := range p99s {
		r := run(0, map[string][3]float64{"thread-view": {0.5, 0.9, p}, "library": {4, 6, 7}})
		r.Tier = "full"
		r.Started = fmt.Sprintf("2026-12-%02dT03:23:00Z", day+i)
		out = append(out, r)
	}
	return out
}

// tonight is the full-tier run after n nights.
func tonight(n int, p99 float64) []result.Run { return nightsFrom(n+1, p99) }

// slowRunner multiplies every latency of a run, as a slower runner does.
func slowRunner(r result.Run, by float64) result.Run {
	e := r.Engines[0]
	acts := append([]result.Action(nil), e.Actions...)
	for i := range acts {
		acts[i].Latency.P50 *= by
		acts[i].Latency.P95 *= by
		acts[i].Latency.P99 *= by
	}
	e.Actions = acts
	r.Engines = []result.Engine{e}
	return r
}

func TestNightlyFailsOnAP99RegressionTwoNightsRunning(t *testing.T) {
	r := Judge(Inputs{Head: tonight(5, 9), History: nights(4, 5, 4.5, 6, 8.5)})
	want := "thread-view p99 regressed since the last 5 nights, two nights running: 9.00 ms (median 5.00, highest 8.50"
	if len(r.Failures) != 1 || !strings.Contains(r.Failures[0], want) {
		t.Fatalf("failures %v", r.Failures)
	}
	if r.TailNights != 5 || !strings.Contains(r.Markdown(), "compared with the last 5 nights") {
		t.Fatalf("comment does not say what it compared:\n%s", r.Markdown())
	}
}

func TestNightlyWatchesAOneNightP99Jump(t *testing.T) {
	r := Judge(Inputs{Head: tonight(4, 9), History: nights(4, 5, 4.5, 6)})
	if len(r.Failures) != 0 {
		t.Fatalf("one night failed: %v", r.Failures)
	}
	if len(r.TailWatch) != 1 || !strings.Contains(r.TailWatch[0], "thread-view p99 is above the last 4 nights tonight only: 9.00 ms") ||
		!strings.Contains(r.Markdown(), "it fails if the next night is too") {
		t.Fatalf("watch %v\n%s", r.TailWatch, r.Markdown())
	}
}

func TestNightlyJudgesNightsInTheOrderTheyRan(t *testing.T) {
	// The jump was the oldest night, not last night: tonight alone stands out.
	h := nights(4, 5, 4.5, 6, 8.5)
	h[0], h[4] = h[4], h[0]
	h[0].Started, h[4].Started = h[4].Started, h[0].Started
	if r := Judge(Inputs{Head: tonight(5, 9), History: h}); len(r.Failures) != 0 {
		t.Fatalf("failures %v", r.Failures)
	}
}

func TestNightlyAllowsForTheRunnerSpeed(t *testing.T) {
	// Last night and tonight ran on runners 60% slower: every action is
	// slower, none regressed.
	h := nights(4, 5, 4.5, 6, 5)
	h[4] = slowRunner(h[4], 1.6)
	r := Judge(Inputs{Head: []result.Run{slowRunner(tonight(5, 5)[0], 1.6)}, History: h})
	if len(r.Failures) != 0 || len(r.TailWatch) != 0 {
		t.Fatalf("failures %v, watch %v", r.Failures, r.TailWatch)
	}
	// The same p99s on a typical runner are a regression.
	h[4] = nights(8)[0]
	h[4].Started = "2026-12-05T03:23:00Z"
	if r := Judge(Inputs{Head: tonight(5, 9), History: h}); len(r.Failures) != 1 {
		t.Fatalf("failures %v", r.Failures)
	}
}

func TestNightlyToleratesNoise(t *testing.T) {
	cases := map[string]struct {
		tonight float64
		history []float64
	}{
		"within the range of recent nights":   {9, []float64{4, 9.5, 5}},
		"above the range but not 50% over":    {6.5, []float64{4.5, 5, 4.8}},
		"50% over but not 2 ms":               {1.6, []float64{1, 1.1, 0.9}},
		"last night's stall, not tonight":     {5, []float64{4, 5, 4.5, 6, 30}},
		"one night of history cannot confirm": {9, []float64{4}},
		"no history":                          {9, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if r := Judge(Inputs{Head: tonight(len(c.history), c.tonight), History: nights(c.history...)}); len(r.Failures) != 0 {
				t.Fatalf("failures %v", r.Failures)
			}
		})
	}
}

func TestRunnerSpeedIsTheMedianP50Ratio(t *testing.T) {
	h := nights(4, 5, 6)
	h[2] = slowRunner(h[2], 2)
	s := runnerSpeed(h, "sqlite")
	if s[0] != 1 || s[1] != 1 || s[2] != 2 {
		t.Fatalf("speed %v", s)
	}
	if s := runnerSpeed(h, "postgres"); s[0] != 1 || s[2] != 1 {
		t.Fatalf("an engine with no runs: %v", s)
	}
}

func TestNewActionsCannotHideARegressionOnAFasterRunner(t *testing.T) {
	// A new action's p50 compared with itself always gives 1, even on
	// a runner twice as fast. Only the two repeated actions tell us that.
	h := nights(4, 4, 4, 9)
	now := slowRunner(tonight(4, 10)[0], 0.5)
	added := run(0, map[string][3]float64{"post": {1, 2, 3}, "upload": {1, 2, 3}, "ask": {1, 2, 3}})
	e := &now.Engines[0]
	e.Actions = append(e.Actions, added.Engines[0].Actions...)
	r := Judge(Inputs{Head: []result.Run{now}, History: h})
	if len(r.Failures) != 1 || !strings.Contains(r.Failures[0], "thread-view p99 regressed") {
		t.Fatalf("new actions masked the second slow night: failures %v", r.Failures)
	}
}

func TestQuickTierCommentSaysWhatGuardsP99(t *testing.T) {
	md := Compare(runs(5, 0.1, normal), runs(5, 0.1, normal)).Markdown()
	if !strings.Contains(md, "What guards p99: its budget, checked on every run") || !strings.Contains(md, "last 7 nights") ||
		!strings.Contains(md, "two nights running") {
		t.Fatalf("comment does not say what guards p99:\n%s", md)
	}
}
