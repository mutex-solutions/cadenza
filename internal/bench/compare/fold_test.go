package compare

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

func TestFoldTakesMediansAndMajorities(t *testing.T) {
	mk := func(p99 float64, settled bool, errors int) result.Run {
		return result.Run{Schema: result.Schema, BinaryBytes: 10, Engines: []result.Engine{{Name: "sqlite",
			Health:  result.Health{Settled: settled, StartupMs: p99},
			Actions: []result.Action{{Name: "a", Errors: errors, Latency: stats.Summary{N: 10, P50: 1, P95: 2, P99: p99}}}}}}
	}
	runs := []result.Run{mk(3, true, 0), mk(100, false, 1), mk(5, true, 0)}
	runs[1].Engines[0].Growth = []result.Growth{{Action: "a", Small: 2, Large: 2}}
	runs[2].Engines[0].Load = &result.Load{MaxSustainedRPS: 99}
	runs[2].ImageBytes = 77
	f := Fold(runs)
	e := f.Engines[0]
	a := e.Actions[0]
	if a.Latency.P99 != 5 || a.Latency.N != 30 || a.Errors != 1 {
		t.Fatalf("action %+v", a)
	}
	if !e.Health.Settled || e.Health.StartupMs != 5 || len(e.Growth) != 1 || e.Load == nil || f.ImageBytes != 77 || f.BinaryBytes != 10 {
		t.Fatalf("engine %+v", e)
	}
	if len(Fold(nil).Engines) != 0 {
		t.Fatal("empty fold")
	}
}

func TestFoldSkipsSkippedActions(t *testing.T) {
	r := result.Run{Engines: []result.Engine{{Name: "sqlite", Actions: []result.Action{{Name: "login", Skipped: "no loopback"}}}}}
	f := Fold([]result.Run{r, r})
	if a := f.Engines[0].Actions[0]; a.Latency.N != 0 || a.Skipped == "" {
		t.Fatalf("skipped action %+v", a)
	}
}
