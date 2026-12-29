package harness

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/testkit/memdir"
)

// cacheDir is shared by the tests so the small library is built once.
var cacheDir string

func TestMain(m *testing.M) {
	os.Exit(memdir.Main(m, func(dir string) { cacheDir = dir }))
}

func smallShape() dataset.Shape {
	return dataset.Shape{Artifacts: 60, Machines: 2, SessionsPerMachine: 2, Received: 12, Seed: 5}
}

func smallOptions(t *testing.T) Options {
	t.Setenv(TraceEnv, "") // Never overwrite profiles from a developer's benchmark run.
	o := QuickOptions()
	o.Shape = smallShape()
	o.CacheDir, o.WorkDir = cacheDir, t.TempDir()
	o.Samples, o.ProfileCalls, o.GrowthArtifacts = 10, 2, 30
	o.BackgroundAtOnce = 1 // these tests ask whether actions work, not how fast the machine's disk is
	return o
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

// For the load test every agent has loadThreads threads of its own, so a long
// soak does not pile its versions onto a few.
func TestEveryAgentHasThreadsForTheLoadTest(t *testing.T) {
	s, err := open(t.Context(), smallOptions(t), Engine{Name: "sqlite"}, "threads")
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if err := s.w.giveEveryAgentThreads(t.Context(), loadThreads); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i, a := range s.w.agents {
		for _, id := range a.threads {
			seen[id] = true
		}
		if len(a.threads) < loadThreads || len(seen) < (i+1)*loadThreads {
			t.Errorf("agent %d has %d threads, all agents so far %d different ones", i, len(a.threads), len(seen))
		}
	}
}
