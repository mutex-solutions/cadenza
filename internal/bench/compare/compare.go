package compare

import (
	"fmt"
	"sort"

	"github.com/mutex-solutions/cadenza/internal/bench/budget"
	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

// Threshold is how much slower a quantile must get, and how surely, to
// count as a regression, and whether a regression fails the build.
type Threshold struct {
	Alpha      float64 // significance of the one-sided Mann-Whitney test
	Relative   float64 // at least this much slower (0.2 = 20%)
	AbsoluteMs float64 // and at least this many milliseconds slower
	// Gates: a regression fails the build. Otherwise it is only reported.
	Gates bool
}

// Thresholds per quantile: the tail is noisier, so it needs a larger change.
// p99 is reported but does not gate: a run's p99 of 200 calls is set by its
// two slowest calls, and in A/A runs (the same server on both sides) it
// failed about 0.4% of action comparisons, about one pull request in eight.
// The nightly full tier (1,000 calls per action) and the p99
// budgets still guard the tail.
var Thresholds = map[string]Threshold{
	"p50": {Alpha: 0.05, Relative: 0.15, AbsoluteMs: 0.2, Gates: true},
	"p95": {Alpha: 0.05, Relative: 0.20, AbsoluteMs: 0.5, Gates: true},
	"p99": {Alpha: 0.05, Relative: 0.30, AbsoluteMs: 1.0},
}

// Cell is one quantile of one action, main against the change.
type Cell struct {
	Base, Head   []float64 // the quantile in each run, ms
	BaseMs       float64   // median over runs
	HeadMs       float64
	Change       float64 // relative: +0.33 is 33% slower
	P            float64 // Mann-Whitney p-value for "head is slower"
	Regression   bool
	Improvement  bool
	OverBudget   bool
	BudgetMs     float64
	HasBaseline  bool
	HasBudgetRow bool
}

// Row is one action on one engine.
type Row struct {
	Engine, Action string
	Cells          map[string]Cell // by quantile name
}

// Report is the judgement of a change.
type Report struct {
	BaseRuns, HeadRuns int
	Rows               []Row
	// Failures are the reasons to fail the build, as sentences.
	Failures []string
	// Notes are regressions of quantiles that do not gate, as sentences.
	Notes []string
	// Head is the change's runs folded into one (medians), for the health table.
	Head result.Run
	// TailNights is how many previous nights the p99 was compared with.
	TailNights int
	// TailWatch are p99s above the last nights tonight only, as sentences:
	// they fail if the next night repeats them.
	TailWatch []string
	// NotCompared are actions with earlier runs on another library only, as sentences.
	NotCompared []string
}

// Inputs are the runs to judge.
type Inputs struct {
	Base, Head []result.Run
	// Health are untimed runs of the change that measured the one-off
	// checks (query growth, binary size); their latencies are ignored.
	Health []result.Run
	// MinRuns is how many runs each side needs; fewer fails (runs were lost).
	MinRuns int
	// BaseRequired: main has a benchmark, so its runs must be there too.
	BaseRequired bool
	// BinaryBytes is the release server binary of the change (web app
	// embedded), measured where it is built; zero when not measured.
	BinaryBytes int64
	// History are previous nights' full-tier runs: the nightly compares its
	// p99 with them (tailRegressions). Empty on pull requests.
	History []result.Run
}

// Judge judges in.Head against in.Base, with the one-off checks from
// in.Health, and fails when runs are missing.
func Judge(in Inputs) Report {
	head := in.Head
	r := Report{BaseRuns: len(in.Base), HeadRuns: len(head), Head: withHealth(Fold(head), in.Health)}
	r.Head.BinaryBytes = max(r.Head.BinaryBytes, in.BinaryBytes)
	r.Failures = append(r.Failures, missingRuns(in)...)
	for _, e := range r.Head.Engines {
		for _, a := range e.Actions {
			if a.Skipped != "" || a.SetupError != "" {
				continue
			}
			row := Row{Engine: e.Name, Action: a.Name, Cells: map[string]Cell{}}
			base := runsAlike(in.Base, e, a)
			if len(base) < len(in.Base) {
				r.addNotCompared(e.Name, a.Name, e.Dataset.Copies)
			}
			for _, q := range budget.Quantiles {
				c := judge(q.Name, values(base, e.Name, a.Name, q.Of), values(head, e.Name, a.Name, q.Of))
				if b, ok := budget.For(e.Name, a.Name); ok {
					c.HasBudgetRow, c.BudgetMs = true, budget.Millis(q.Budget(b))
					c.OverBudget = c.HeadMs > c.BudgetMs
				}
				row.Cells[q.Name] = c
				if c.Regression {
					r.addRegression(e.Name, a.Name, q.Name, c)
				}
			}
			r.Rows = append(r.Rows, row)
		}
	}
	sort.SliceStable(r.Rows, func(i, j int) bool {
		if r.Rows[i].Engine != r.Rows[j].Engine {
			return r.Rows[i].Engine < r.Rows[j].Engine
		}
		return r.Rows[i].Action < r.Rows[j].Action
	})
	r.Failures = append(r.Failures, budget.Check(r.Head)...)
	if len(in.History) > 0 {
		r.TailNights = len(in.History)
		failures, watch := tailRegressions(in.History, r.Head)
		r.Failures = append(r.Failures, failures...)
		r.TailWatch = watch
	}
	return r
}

func (r *Report) addRegression(engine, action, quantile string, c Cell) {
	msg := fmt.Sprintf("%s: %s %s regressed %.2f → %.2f ms (%+.0f%%, p = %.3f)",
		engine, action, quantile, c.BaseMs, c.HeadMs, 100*c.Change, c.P)
	if Thresholds[quantile].Gates {
		r.Failures = append(r.Failures, msg)
		return
	}
	r.Notes = append(r.Notes, msg)
}

func judge(quantile string, base, head []float64) Cell {
	c := Cell{Base: base, Head: head, HeadMs: stats.Median(head), P: 1}
	if len(base) == 0 || len(head) == 0 {
		return c
	}
	c.HasBaseline = true
	c.BaseMs = stats.Median(base)
	if c.BaseMs > 0 {
		c.Change = (c.HeadMs - c.BaseMs) / c.BaseMs
	}
	t := Thresholds[quantile]
	c.P = stats.MannWhitneyGreater(base, head)
	big := c.Change >= t.Relative && c.HeadMs-c.BaseMs >= t.AbsoluteMs
	c.Regression = big && c.P < t.Alpha && mostPairsSlower(base, head, t.Relative/2)
	pFaster := stats.MannWhitneyGreater(head, base)
	c.Improvement = -c.Change >= t.Relative && c.BaseMs-c.HeadMs >= t.AbsoluteMs && pFaster < t.Alpha
	return c
}

// pairShare is the share of paired runs that must each be slower for a
// regression: main and the change run alternately on one runner, so a real
// slowdown shows in (nearly) every pair, while a shared runner's drift
// shows in some (it once flagged +22% on a test-only change).
const pairShare = 0.8

// mostPairsSlower reports whether at least pairShare of the paired runs
// (base[i] then head[i]) have head slower by rel. Without pairs (runs
// missing on one side) it doesn't hold the verdict back.
func mostPairsSlower(base, head []float64, rel float64) bool {
	if len(base) != len(head) || len(base) < 3 {
		return true
	}
	slower := 0
	for i := range base {
		if head[i] >= base[i]*(1+rel) {
			slower++
		}
	}
	return float64(slower) >= pairShare*float64(len(base))
}

func values(runs []result.Run, engine, action string, of func(stats.Summary) float64) []float64 {
	var out []float64
	for _, r := range runs {
		for _, e := range r.Engines {
			if e.Name != engine {
				continue
			}
			if a, ok := e.Find(action); ok && a.Skipped == "" && a.Latency.N > 0 {
				out = append(out, of(a.Latency))
			}
		}
	}
	return out
}

// missingRuns fails a comparison made on fewer runs than were planned.
func missingRuns(in Inputs) []string {
	var out []string
	if len(in.Head) < in.MinRuns {
		out = append(out, fmt.Sprintf("only %d of %d runs of this change produced results", len(in.Head), in.MinRuns))
	}
	if in.BaseRequired && len(in.Base) < in.MinRuns {
		out = append(out, fmt.Sprintf("only %d of %d runs of main produced results", len(in.Base), in.MinRuns))
	}
	return out
}

func withHealth(folded result.Run, health []result.Run) result.Run {
	for _, h := range health {
		folded.BinaryBytes = max(folded.BinaryBytes, h.BinaryBytes)
		folded.ImageBytes = max(folded.ImageBytes, h.ImageBytes)
		for i := range folded.Engines {
			for _, he := range h.Engines {
				if he.Name == folded.Engines[i].Name && len(folded.Engines[i].Growth) == 0 {
					folded.Engines[i].Growth = he.Growth
				}
			}
		}
	}
	return folded
}
