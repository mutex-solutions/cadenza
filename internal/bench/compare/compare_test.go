package compare

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

// run makes a one-engine run where every action has the given p50, p95 and
// p99 (ms) plus a small per-run jitter so ties are rare, as on a real runner.
func run(jitter float64, actions map[string][3]float64) result.Run {
	e := result.Engine{Name: "sqlite", Health: result.Health{Settled: true, StartupMs: 5}}
	for name, q := range actions {
		e.Actions = append(e.Actions, result.Action{Name: name, Latency: stats.Summary{N: 200,
			P50: q[0] + jitter, P95: q[1] + jitter, P99: q[2] + jitter}})
	}
	return result.Run{Schema: result.Schema, Tier: "quick", Engines: []result.Engine{e}}
}

// runs makes n runs whose jitter walks through ±spread.
func runs(n int, spread float64, actions map[string][3]float64) []result.Run {
	var out []result.Run
	for i := range n {
		out = append(out, run(spread*(float64(i)/float64(n-1)-0.5), actions))
	}
	return out
}

var normal = map[string][3]float64{"thread-view": {0.5, 0.9, 1.2}, "library": {4, 6, 7}}

func TestCatchesADeliberatelySlowAction(t *testing.T) {
	slow := map[string][3]float64{"thread-view": {5.5, 5.9, 6.2}, "library": {4, 6, 7}} // +5 ms injected
	r := Compare(runs(5, 0.1, normal), runs(5, 0.1, slow))
	if len(r.Failures) == 0 {
		t.Fatal("a 5 ms slowdown passed")
	}
	for _, f := range r.Failures {
		if !strings.Contains(f, "thread-view") {
			t.Errorf("unrelated failure: %s", f)
		}
	}
	c := r.Rows[1].Cells["p95"] // rows sort: library, thread-view
	if r.Rows[1].Action != "thread-view" || !c.Regression || c.P >= 0.05 || c.Change < 4 {
		t.Fatalf("thread-view p95 cell %+v", c)
	}
	md := r.Markdown()
	if !strings.Contains(md, "0.90 → 5.90") || !strings.Contains(md, "🔺") || !strings.Contains(md, Marker) || !strings.Contains(md, "❌") {
		t.Fatalf("comment does not show the regression:\n%s", md)
	}
}

func TestNoiseDoesNotFail(t *testing.T) {
	// Same distribution, jitter in a different order: nothing to report.
	base := runs(5, 0.3, normal)
	head := runs(5, 0.3, normal)
	head[0], head[4] = head[4], head[0]
	r := Compare(base, head)
	if len(r.Failures) != 0 {
		t.Fatalf("noise failed the build: %v", r.Failures)
	}
	if !strings.Contains(r.Markdown(), "✅") {
		t.Fatal("no pass mark")
	}
}

func TestSmallAbsoluteChangesAreTolerated(t *testing.T) {
	// +40% but only 0.2 ms at p95: under the absolute floor.
	tiny := map[string][3]float64{"thread-view": {0.5, 0.5, 0.5}}
	tinySlower := map[string][3]float64{"thread-view": {0.55, 0.7, 0.7}}
	if r := Compare(runs(5, 0.01, tiny), runs(5, 0.01, tinySlower)); len(r.Failures) != 0 {
		t.Fatalf("sub-millisecond change failed: %v", r.Failures)
	}
}

func TestOneNoisyRunIsNotARegression(t *testing.T) {
	// One head run is 10× slower (a hiccup), the others match main.
	head := runs(5, 0.1, normal)
	head[2] = run(0, map[string][3]float64{"thread-view": {5, 9, 12}, "library": {4, 6, 7}})
	if r := Compare(runs(5, 0.1, normal), head); len(r.Failures) != 0 {
		t.Fatalf("a single slow run failed the build: %v", r.Failures)
	}
}

func TestImprovementsAreMarked(t *testing.T) {
	fast := map[string][3]float64{"thread-view": {0.1, 0.2, 0.2}, "library": {1, 2, 3}}
	r := Compare(runs(5, 0.05, normal), runs(5, 0.05, fast))
	if len(r.Failures) != 0 || !r.Rows[0].Cells["p95"].Improvement || !strings.Contains(r.Markdown(), "▽") {
		t.Fatalf("improvement not marked: %+v", r.Rows[0].Cells["p95"])
	}
}

func TestWithoutMainOnlyBudgetsCount(t *testing.T) {
	r := Compare(nil, runs(3, 0.1, normal))
	if r.BaseRuns != 0 || len(r.Failures) != 0 || r.Rows[0].Cells["p95"].HasBaseline {
		t.Fatalf("report %+v", r)
	}
	if !strings.Contains(r.Markdown(), "no benchmark to compare with") {
		t.Fatal("comment should say there is no baseline")
	}
}

func TestBudgetBreachFails(t *testing.T) {
	over := map[string][3]float64{"thread-view": {500, 900, 1200}}
	r := Compare(nil, runs(3, 0.1, over))
	if len(r.Failures) == 0 || !r.Rows[0].Cells["p99"].OverBudget || !strings.Contains(r.Markdown(), "⛔") {
		t.Fatalf("budget breach passed: %v", r.Failures)
	}
}

func TestJudgeNeedsBothSides(t *testing.T) {
	c := judge("p95", nil, []float64{1, 2})
	if c.HasBaseline || c.Regression || c.HeadMs != 1.5 {
		t.Fatalf("cell %+v", c)
	}
}

func TestNumFormatting(t *testing.T) {
	for v, want := range map[float64]string{0.123: "0.12", 12.34: "12.3", 123.4: "123"} {
		if got := num(v); got != want {
			t.Errorf("num(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestSetupFailuresFailAndSkipsAreListed(t *testing.T) {
	head := run(0, normal)
	head.Engines[0].Actions = append(head.Engines[0].Actions,
		result.Action{Name: "pair-start", SetupError: "refused"}, result.Action{Name: "login", Skipped: "no loopback"})
	r := Compare(nil, []result.Run{head, head, head})
	if !strings.Contains(strings.Join(r.Failures, "\n"), "pair-start was not measured") {
		t.Fatalf("setup failure passed: %v", r.Failures)
	}
	if md := r.Markdown(); !strings.Contains(md, "login not measured: no loopback") {
		t.Fatalf("skipped action not listed:\n%s", md)
	}
}

func TestFullTierSectionsAreShown(t *testing.T) {
	r := run(0, normal)
	r.Engines[0].Load = &result.Load{ExpectedRPS: 18, MaxSustainedRPS: 2000, Graceful: true, Recovered: true}
	r.Engines[0].Soak = &result.Soak{Seconds: 600, RPS: 1000, HeapStartMB: 40, HeapEndMB: 41}
	r.Engines[0].Health.SlowQueries = []sqlcount.SlowQuery{{SQL: "SELECT slow", Count: 2, MaxMs: 40}}
	r.Engines[0].Actions[0].Errors, r.Engines[0].Actions[0].KnownIssue = 2, "issues/27"
	md := Compare(nil, []result.Run{r}).Markdown()
	for _, want := range []string{"quick tier", "sustained 2000/s", "Soak: 600 s", "SELECT slow", "known issue issues/27"} {
		if !strings.Contains(md, want) {
			t.Errorf("comment lacks %q", want)
		}
	}
}

// A slower p99 alone is reported, not failed (issue #38): five quick-tier
// runs cannot judge the tail reliably.
func TestP99RegressionIsReportedNotFailed(t *testing.T) {
	tail := map[string][3]float64{"thread-view": {0.5, 0.9, 9.2}, "library": {4, 6, 7}} // p99 +8 ms only
	r := Compare(runs(5, 0.1, normal), runs(5, 0.1, tail))
	if len(r.Failures) != 0 {
		t.Fatalf("a p99-only change failed: %v", r.Failures)
	}
	if len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "thread-view p99 regressed") {
		t.Fatalf("notes %v", r.Notes)
	}
	md := r.Markdown()
	for _, want := range []string{"✅", "🔺", "ℹ️ sqlite: thread-view p99 regressed"} {
		if !strings.Contains(md, want) {
			t.Errorf("comment lacks %q:\n%s", want, md)
		}
	}
}

// Runner drift that slows only some of the alternating pairs is not a
// regression, even when the medians and the rank test say so (#143); a
// slowdown in every pair still is.
func TestDriftInSomePairsIsNotARegression(t *testing.T) {
	base := []float64{10, 10, 10, 10, 10}
	if c := judge("p50", base, []float64{10.2, 10.3, 14, 14, 14}); c.Regression {
		t.Fatalf("drift in three of five pairs: %+v", c)
	}
	if c := judge("p50", base, []float64{13, 13.5, 14, 14, 14}); !c.Regression {
		t.Fatalf("slower in every pair: %+v", c)
	}
}
