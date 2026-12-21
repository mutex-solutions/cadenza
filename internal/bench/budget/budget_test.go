package budget

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

func healthy() result.Engine {
	return result.Engine{Name: "sqlite", Dataset: result.Dataset{Artifacts: 10000}, Health: result.Health{Settled: true, StartupMs: 10},
		Actions: []result.Action{{Name: "thread-view", Latency: stats.Summary{N: 200, P50: 0.1, P95: 0.2, P99: 0.3}}}}
}

func check(e result.Engine) []string {
	return Check(result.Run{Engines: []result.Engine{e}})
}

func TestHealthyRunPasses(t *testing.T) {
	if f := check(healthy()); len(f) != 0 {
		t.Fatalf("failures: %v", f)
	}
}

func TestEveryKindOfFailureIsReported(t *testing.T) {
	cases := map[string]func(*result.Engine){
		"over the":            func(e *result.Engine) { e.Actions[0].Latency.P99 = 1e6 },
		"failed 2 of 202":     func(e *result.Engine) { e.Actions[0].Errors, e.Actions[0].FirstError = 2, "boom" },
		"has no budget":       func(e *result.Engine) { e.Actions[0].Name = "brand-new" },
		"grows with":          func(e *result.Engine) { e.Growth = []result.Growth{{Action: "x", Small: 3, Large: 4}} },
		"did not settle":      func(e *result.Engine) { e.Health.Settled = false },
		"startup took":        func(e *result.Engine) { e.Health.StartupMs = 1e6 },
		"memory leak":         func(e *result.Engine) { e.Soak = &result.Soak{Leak: true, BytesPerRequest: 4096} },
		"fell behind":         func(e *result.Engine) { e.Soak = &result.Soak{Degraded: true} },
		"under the":           func(e *result.Engine) { e.Load = &result.Load{MaxSustainedRPS: 10, Graceful: true, Recovered: true} },
		"degrade gracefully":  func(e *result.Engine) { e.Load = &result.Load{MaxSustainedRPS: 1000, Recovered: true} },
		"did not recover":     func(e *result.Engine) { e.Load = &result.Load{MaxSustainedRPS: 1000, Graceful: true} },
		"sqlite: thread-view": func(e *result.Engine) { e.Actions[0].Latency.P50 = 1e6 },
	}
	for want, breakIt := range cases {
		e := healthy()
		breakIt(&e)
		got := strings.Join(check(e), "\n")
		if !strings.Contains(got, want) {
			t.Errorf("want a failure containing %q, got %q", want, got)
		}
	}
}

func TestKnownIssueToleratesOnlyAFewErrors(t *testing.T) {
	e := healthy()
	e.Actions[0].Errors, e.Actions[0].KnownIssue = 2, "https://example.com/issues/1" // 2 of 202: under 1%
	if f := check(e); len(f) != 0 {
		t.Fatalf("failures: %v", f)
	}
	e.Actions[0].Errors = 5 // 5 of 205: over 1%
	if f := check(e); len(f) != 1 || !strings.Contains(f[0], "failed 5 of 205") {
		t.Fatalf("failures: %v", f)
	}
	e.Actions[0].Errors, e.Actions[0].Latency.N = 200, 0 // fully broken
	if f := check(e); len(f) != 1 || !strings.Contains(f[0], "no successful call") {
		t.Fatalf("failures: %v", f)
	}
}

func TestFailedSetupFails(t *testing.T) {
	e := healthy()
	e.Actions[0].SetupError, e.Actions[0].Latency = "pairing refused", stats.Summary{}
	if f := check(e); len(f) != 1 || !strings.Contains(f[0], "setup failed: pairing refused") {
		t.Fatalf("failures: %v", f)
	}
}

func TestSkippedActionsAreNotJudged(t *testing.T) {
	e := healthy()
	e.Actions[0].Skipped, e.Actions[0].Latency.P99 = "no loopback", 1e6
	if f := check(e); len(f) != 0 {
		t.Fatalf("failures: %v", f)
	}
}

func TestSizes(t *testing.T) {
	f := Check(result.Run{BinaryBytes: MaxBinaryBytes + 1, ImageBytes: MaxImageBytes + 1})
	if len(f) != 2 || !strings.Contains(f[0], "binary") || !strings.Contains(f[1], "image") {
		t.Fatalf("failures: %v", f)
	}
}

func TestEngineFactorScales(t *testing.T) {
	base, _ := For("sqlite", "thread-view")
	pg, _ := For("postgres", "thread-view")
	other, _ := For("unknown-engine", "thread-view")
	want := time.Duration(float64(base.P99) * EngineFactor["postgres"])
	if pg.P99 != want || other != base {
		t.Fatalf("sqlite %v postgres %v other %v", base, pg, other)
	}
	if _, ok := For("sqlite", "nope"); ok {
		t.Fatal("unknown action has a budget")
	}
	if p, ok := P99("postgres", "thread-view"); !ok || p != pg.P99 {
		t.Fatal("P99 disagrees with For")
	}
}

func TestEveryBudgetIsOrdered(t *testing.T) {
	for name, b := range Actions {
		if b.P50 <= 0 || b.P50 > b.P95 || b.P95 > b.P99 {
			t.Errorf("%s: budget %v is not p50 ≤ p95 ≤ p99", name, b)
		}
	}
}

func TestPostgresCommitsHaveTheirOwnP99(t *testing.T) {
	write, _ := For("postgres", "ask-decision")
	if !write.Commits || write.P99 != CommitP99["postgres"] || write.P95 != 20*time.Millisecond {
		t.Fatalf("a Postgres write: %+v", write)
	}
	if read, _ := For("postgres", "thread-view"); read.Commits || read.P99 != 37500*time.Microsecond {
		t.Fatalf("a Postgres read: %+v", read)
	}
	if lite, _ := For("sqlite", "ask-decision"); lite.P99 != 25*time.Millisecond {
		t.Fatalf("a SQLite write: %+v", lite)
	}
}

func TestEachEngineHasItsOwnLeastRate(t *testing.T) {
	load := &result.Load{MaxSustainedRPS: 100, Graceful: true, Recovered: true}
	for engine, fails := range map[string]bool{"sqlite": true, "postgres": false} {
		e := healthy()
		e.Name, e.Load = engine, load
		if f := check(e); (len(f) != 0) != fails {
			t.Errorf("%s at 100 requests/s: failures %v", engine, f)
		}
	}
}
