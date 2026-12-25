package compare

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// received makes every run's library hold n received copies, with
// library-page answering in ms.
func received(runs []result.Run, n int, ms float64) []result.Run {
	for i := range runs {
		e := &runs[i].Engines[0]
		e.Dataset.Copies = n
		page := e.Actions[0]
		page.Name, page.Endpoint = "library-page", libraryEndpoint
		page.Latency.P50, page.Latency.P95, page.Latency.P99 = ms+float64(i)/100, ms+float64(i)/100, ms+float64(i)/100
		e.Actions = append(e.Actions, page)
	}
	return runs
}

func TestALibraryWithMoreReceivedCopiesIsNotARegression(t *testing.T) {
	r := Compare(received(runs(5, 0.1, normal), 0, 4), received(runs(5, 0.1, normal), 660, 8))
	if len(r.Failures) != 0 {
		t.Fatalf("the larger library failed the build: %v", r.Failures)
	}
	if len(r.NotCompared) != 1 || !strings.Contains(r.Markdown(), "library-page is not compared with earlier runs") {
		t.Fatalf("the comment does not say so: %v", r.NotCompared)
	}
	// The other actions don't read them: a slower one still fails.
	slow := map[string][3]float64{"thread-view": {5.5, 5.9, 6.2}, "library": {4, 6, 7}}
	r = Compare(received(runs(5, 0.1, normal), 0, 4), received(runs(5, 0.1, slow), 660, 8))
	if len(r.Failures) == 0 || !strings.Contains(r.Failures[0], "thread-view") {
		t.Fatalf("failures %v", r.Failures)
	}
}

func TestASlowerPageOnTheSameLibraryFails(t *testing.T) {
	r := Compare(received(runs(5, 0.1, normal), 660, 4), received(runs(5, 0.1, normal), 660, 8))
	if len(r.Failures) == 0 || !strings.Contains(r.Failures[0], "library-page") {
		t.Fatalf("failures %v", r.Failures)
	}
}

func TestNightlyLeavesOutNightsOnAnotherLibrary(t *testing.T) {
	// Two nights on the larger library, after four on the smaller one.
	history := append(received(nights(4, 4, 4, 4), 0, 4), received(nightsFrom(5, 4), 660, 9)...)
	r := Judge(Inputs{Head: received(tonight(5, 4), 660, 9.5), History: history})
	if len(r.Failures) != 0 || len(r.TailWatch) != 0 {
		t.Fatalf("failures %v, watch %v", r.Failures, r.TailWatch)
	}
}
