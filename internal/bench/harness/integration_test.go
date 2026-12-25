package harness

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/compare"
	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// cacheDir is shared by the tests so the small library is built once.
var cacheDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "cadenza-bench-test-")
	if err != nil {
		panic(err)
	}
	cacheDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func smallShape() dataset.Shape {
	return dataset.Shape{Artifacts: 60, Machines: 2, SessionsPerMachine: 2, Seed: 5}
}

func smallOptions(t *testing.T) Options {
	o := QuickOptions()
	o.Shape = smallShape()
	o.CacheDir, o.WorkDir = cacheDir, t.TempDir()
	o.Samples, o.ProfileCalls, o.GrowthArtifacts = 10, 2, 30
	return o
}

// The whole quick tier on a small library: every action works and is
// measured, costs and health are recorded.
func TestQuickTierMeasuresEveryAction(t *testing.T) {
	r, err := Run(context.Background(), smallOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	e := r.Engines[0]
	if len(e.Actions) != len(Actions()) || e.Dataset.Artifacts != 60 || e.Dataset.Machines != 2 {
		t.Fatalf("actions %d, dataset %+v", len(e.Actions), e.Dataset)
	}
	for _, a := range e.Actions {
		checkMeasured(t, a)
	}
	if !e.Health.Settled || e.Health.StartupMs <= 0 || len(e.Growth) == 0 {
		t.Fatalf("health %+v growth %d", e.Health, len(e.Growth))
	}
	for _, g := range e.Growth {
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
	if (a.Errors > 0 && a.KnownIssue == "") || a.Latency.N+a.Errors != samplesWant(a.Name) {
		t.Errorf("%s: %d errors (%s), %d samples", a.Name, a.Errors, a.FirstError, a.Latency.N)
	}
	if action, _ := byName(a.Name); action.Call != nil && (a.Cost == nil || a.Cost.AllocBytes == 0) {
		t.Errorf("%s has no cost", a.Name)
	}
}

// samplesWant is the sample count smallOptions gives an action.
func samplesWant(name string) int {
	a, _ := byName(name)
	return a.samples(10)
}

// The self-test: a change that makes one action slower fails the comparison,
// and only for that action.
func TestComparisonCatchesAnInjectedSlowAction(t *testing.T) {
	o := smallOptions(t)
	o.Only, o.Samples, o.GrowthArtifacts = []string{"thread-view", "me"}, 20, 0
	run := func(f Fault) result.Run {
		o.Fault = f
		r, err := Run(context.Background(), o)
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
	slow := Fault{SlowEndpoint: "thread-view", Delay: 150 * time.Millisecond}
	var base, head []result.Run
	for i := range 4 {
		if i%2 == 0 {
			base = append(base, run(Fault{}))
			head = append(head, run(slow))
		} else {
			head = append(head, run(slow))
			base = append(base, run(Fault{}))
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

// The self-test for memory: a handler that keeps half a megabyte per request
// is caught by the soak; the same soak without it is not. The short soak runs
// at a low rate and judges against a wide limit: a shared CI machine's heap
// noise over a couple of seconds can look like a few KB per request, so the
// 512 B budget would make this test depend on the machine's load.
func TestSoakCatchesAnInjectedLeak(t *testing.T) {
	const leakBudget = 64 << 10
	o := smallOptions(t)
	o.SoakDuration, o.SoakInterval = 3*time.Second, 100*time.Millisecond
	o.LeakBytesPerRequest = leakBudget
	soakWith := func(f Fault) *result.Soak {
		env, err := Start(context.Background(), Engine{Name: "sqlite"}, o.Shape, cacheDir, t.TempDir(), f)
		if err != nil {
			t.Fatal(err)
		}
		defer env.Close()
		w, err := NewWorld(context.Background(), NewClient(env.URL), env.Manifest)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		return soak(context.Background(), w, Actions(), 20, o)
	}
	if s := soakWith(Fault{LeakBytes: 512 << 10}); !s.Leak || s.BytesPerRequest < 4*leakBudget {
		t.Fatalf("leak not caught: %.0f bytes/request, R² %.2f", s.BytesPerRequest, s.Fit.R2)
	}
	if s := soakWith(Fault{}); s.Leak || s.BytesPerRequest > leakBudget {
		t.Fatalf("clean server called leaky: %.0f bytes/request, R² %.2f", s.BytesPerRequest, s.Fit.R2)
	}
}

// The load test ramps, bisects, overloads and checks recovery. The budget
// here passes only the first step, so the shape of the search is fixed.
func TestLoadTestFindsTheLastStepWithinBudget(t *testing.T) {
	l := loadWithin(t, func(step int) bool { return step == 0 })
	first := l.Steps[0].OfferedRPS
	if l.MaxSustainedRPS != first || len(l.Steps) != 2+bisections || l.Overload.OfferedRPS != 2*first || l.Recovery.OfferedRPS != first/2 {
		t.Fatalf("load %+v", l)
	}
	if l.Recovered || l.RecoveryWindows != recoveryWindows || !l.Steps[0].OK || l.Steps[0].Errors != 0 {
		t.Fatalf("judgement wrong: %+v", l)
	}
}

// One window over budget after the overload is not a server that stays
// slow: the next window decides.
func TestRecoveryIsTheFirstWindowWithinBudget(t *testing.T) {
	firstWindow := 2 + bisections + 1 // the steps before it: the ramp, the search and the overload
	l := loadWithin(t, func(step int) bool { return step == 0 || step > firstWindow })
	if !l.Recovered || l.RecoveryWindows != 2 || !l.Recovery.OK {
		t.Fatalf("recovery %+v after %d windows, recovered %v", l.Recovery, l.RecoveryWindows, l.Recovered)
	}
}

// loadWithin runs the load test on a small library with every action
// within budget in the steps (counted from 0) that within says.
func loadWithin(t *testing.T, within func(step int) bool) *result.Load {
	t.Helper()
	o := smallOptions(t)
	o.StepDuration, o.OverloadDuration, o.RecoveryDuration, o.StepPause = time.Second/2, time.Second/2, time.Second/2, 0
	o.MinSamplesP99 = 1
	steps := 0
	o.P99Limit = func(string, string) (time.Duration, bool) {
		if within(steps) {
			return time.Hour, true
		}
		return time.Nanosecond, true
	}
	env, err := Start(context.Background(), Engine{Name: "sqlite"}, o.Shape, cacheDir, t.TempDir(), Fault{})
	if err != nil {
		t.Fatal(err)
	}
	defer env.Close()
	w, err := NewWorld(context.Background(), NewClient(env.URL), env.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	o.Log = stepCounter{&steps}
	return loadTest(context.Background(), w, "sqlite", Actions(), o)
}

type stepCounter struct{ n *int }

func (s stepCounter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "load ") {
		*s.n++
	}
	return len(p), nil
}

// With the samples a benchmark run takes, the session that asks never has
// more questions open than the server lets one session have: the actions
// that ask after the first two hundred still work.
func TestAsksOfAWholeRunStayUnderTheSessionLimit(t *testing.T) {
	o := smallOptions(t)
	o.Only, o.Samples, o.ProfileCalls, o.GrowthArtifacts = []string{"ask", "ask-decision", "dismiss", "wait"}, 200, 20, 0
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range r.Engines[0].Actions {
		if a.Errors > 0 || a.SetupError != "" || a.Latency.N != 200 {
			t.Errorf("%s: %d samples, %d errors (%s), setup: %s", a.Name, a.Latency.N, a.Errors, a.FirstError, a.SetupError)
		}
	}
}
