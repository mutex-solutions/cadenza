package selftest

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/compare"
	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/bench/harness"
	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/testkit/memdir"
)

// cacheDir is shared by the tests so the small library is built once.
var cacheDir string

func TestMain(m *testing.M) {
	os.Exit(memdir.Main(m, func(dir string) { cacheDir = dir }))
}

func smallOptions(t *testing.T) harness.Options {
	t.Setenv(harness.TraceEnv, "") // Never overwrite profiles from a developer's benchmark run.
	o := harness.QuickOptions()
	o.Shape = dataset.Shape{Artifacts: 60, Machines: 2, SessionsPerMachine: 2, Received: 12, Seed: 5}
	o.CacheDir, o.WorkDir = cacheDir, t.TempDir()
	o.Samples, o.ProfileCalls, o.GrowthArtifacts = 10, 2, 30
	o.BackgroundAtOnce = 1 // these tests ask whether actions work, not how fast the machine's disk is
	return o
}

// The whole quick tier on a small library: every action works and is
// measured, costs and health are recorded.
func TestQuickTierMeasuresEveryAction(t *testing.T) {
	r, err := harness.Run(context.Background(), smallOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	e := r.Engines[0]
	if len(e.Actions) != len(harness.Actions()) || e.Dataset.Artifacts != 60 || e.Dataset.Machines != 2 {
		t.Fatalf("actions %d, dataset %+v", len(e.Actions), e.Dataset)
	}
	for _, a := range e.Actions {
		checkMeasured(t, a)
	}
	if !e.Health.Settled || e.Health.StartupMs <= 0 || len(e.Growth) == 0 {
		t.Fatalf("health %+v growth %d", e.Health, len(e.Growth))
	}
	for _, g := range e.Growth {
		// The small library may have no picture to show; a page with any
		// reads their files once more, however many there are.
		if strings.HasPrefix(g.Action, "library-") {
			g.Small++
		}
		if g.Grew() {
			t.Errorf("%s grew from %.1f to %.1f queries between 30 and 60 artifacts", g.Action, g.Small, g.Large)
		}
	}
}

// checkMeasured fails when an action errored, missed samples or has no cost.
func checkMeasured(t *testing.T, a result.Action) {
	t.Helper()
	if a.Skipped != "" {
		if !strings.Contains(a.Skipped, "loopback") {
			t.Errorf("%s skipped: %s", a.Name, a.Skipped)
		}
		return
	}
	if (a.Errors > 0 && a.KnownIssue == "") || a.Latency.N+a.Errors != samplesWant(t, a.Name) {
		t.Errorf("%s: %d errors (%s), %d samples, setup: %s", a.Name, a.Errors, a.FirstError, a.Latency.N, a.SetupError)
	}
	if byName(t, a.Name).Call != nil && (a.Cost == nil || a.Cost.AllocBytes == 0) {
		t.Errorf("%s has no cost", a.Name)
	}
}

// samplesWant is the sample count smallOptions gives an action.
func samplesWant(t *testing.T, name string) int {
	t.Helper()
	if most := byName(t, name).MaxSamples; most > 0 {
		return min(10, most)
	}
	return 10
}

func byName(t *testing.T, name string) harness.Action {
	t.Helper()
	for _, a := range harness.Actions() {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("no action %s", name)
	return harness.Action{}
}

// The self-test: a change that makes one action slower fails the comparison,
// and only for that action.
func TestComparisonCatchesAnInjectedSlowAction(t *testing.T) {
	o := smallOptions(t)
	o.Only, o.Samples, o.GrowthArtifacts = []string{"thread-view", "me"}, 20, 0
	run := func(f harness.Fault) result.Run {
		o.Fault = f
		r, err := harness.Run(context.Background(), o)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// Base and head runs alternate, so a change in the shared CI runner's
	// load lands on both sides; running all of one side first made the
	// untouched action look slower too. The pairs swap order (ABBA), as the
	// benchmark workflow does, so neither side always runs after the other.
	// 150 ms is well above that noise. The untouched action may still look a
	// few milliseconds slower on a busy machine, which is not judged here
	// (the compare package's tests do, on fixed numbers): it must only not
	// have the delay.
	slow := harness.Fault{SlowEndpoint: "thread-view", Delay: 150 * time.Millisecond}
	var base, head []result.Run
	for i := range 4 {
		if i%2 == 0 {
			base = append(base, run(harness.Fault{}))
			head = append(head, run(slow))
		} else {
			head = append(head, run(slow))
			base = append(base, run(harness.Fault{}))
		}
	}
	rep := compare.Judge(compare.Inputs{Base: base, Head: head})
	cells := map[string]compare.Cell{}
	for _, row := range rep.Rows {
		cells[row.Action] = row.Cells["p50"]
	}
	if c := cells["thread-view"]; !c.Regression {
		t.Errorf("the slow action was not caught: %+v; failures: %v", c, rep.Failures)
	}
	half := float64(slow.Delay.Milliseconds()) / 2
	if c := cells["me"]; !c.HasBaseline || c.HeadMs-c.BaseMs > half {
		t.Errorf("the untouched action got the delay too: %+v", c)
	}
}

// With the samples a benchmark run takes, the session that asks never has
// more questions open than the server lets one session have: the actions
// that ask after the first two hundred still work.
func TestAsksOfAWholeRunStayUnderTheSessionLimit(t *testing.T) {
	o := smallOptions(t)
	o.Only, o.Samples, o.ProfileCalls, o.GrowthArtifacts = []string{"ask", "ask-decision", "dismiss", "wait"}, 200, 20, 0
	r, err := harness.Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range r.Engines[0].Actions {
		if a.Errors > 0 || a.SetupError != "" || a.Latency.N != 200 {
			t.Errorf("%s: %d samples, %d errors (%s), setup: %s", a.Name, a.Latency.N, a.Errors, a.FirstError, a.SetupError)
		}
	}
}
