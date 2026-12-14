package compare

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

func TestLostRunsFail(t *testing.T) {
	r := Judge(Inputs{Base: runs(3, 0.1, normal), Head: runs(5, 0.1, normal), MinRuns: 5, BaseRequired: true})
	if len(r.Failures) != 1 || !strings.Contains(r.Failures[0], "only 3 of 5 runs of main") {
		t.Fatalf("failures %v", r.Failures)
	}
	r = Judge(Inputs{Head: runs(4, 0.1, normal), MinRuns: 5})
	if len(r.Failures) != 1 || !strings.Contains(r.Failures[0], "only 4 of 5 runs of this change") {
		t.Fatalf("failures %v", r.Failures)
	}
	if r := Judge(Inputs{Head: runs(5, 0.1, normal), MinRuns: 5}); len(r.Failures) != 0 {
		t.Fatalf("main without a benchmark is not required: %v", r.Failures)
	}
}

func TestReleaseBinarySizeIsChecked(t *testing.T) {
	r := Judge(Inputs{Head: runs(5, 0.1, normal), BinaryBytes: 1 << 40})
	if len(r.Failures) != 1 || !strings.Contains(r.Failures[0], "server binary") || r.Head.BinaryBytes != 1<<40 {
		t.Fatalf("failures %v", r.Failures)
	}
}

func TestHealthRunsSupplyOneOffChecks(t *testing.T) {
	health := run(0, normal)
	health.BinaryBytes = 1 << 40 // over budget
	health.Engines[0].Growth = []result.Growth{{Action: "library", Small: 2, Large: 3}}
	health.Engines[0].Actions[0].Latency.P99 = 1e6 // ignored: health runs are not timed
	r := Judge(Inputs{Head: runs(5, 0.1, normal), Health: []result.Run{health}})
	got := strings.Join(r.Failures, "\n")
	if len(r.Failures) != 2 || !strings.Contains(got, "server binary") || !strings.Contains(got, "grows with the library") {
		t.Fatalf("failures %v", r.Failures)
	}
}
