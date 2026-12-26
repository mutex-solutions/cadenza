package harness

import (
	"fmt"
	"io"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
)

// Tiers: quick on every pull request, full on demand and nightly.
const (
	TierQuick = "quick"
	TierFull  = "full"
)

// growthArtifacts is the small library queries per action are compared on.
const growthArtifacts = 1000

// Options configure a run.
type Options struct {
	Tier    string
	Engines []Engine
	Shape   dataset.Shape
	// GrowthArtifacts is the size of the small library for the queries-per-
	// action comparison; zero skips it.
	GrowthArtifacts int
	CacheDir        string
	WorkDir         string
	// Samples is how many calls of each action are timed; ProfileCalls how
	// many are profiled alone.
	Samples      int
	ProfileCalls int
	// BackgroundAtOnce caps the requests of the background load that run at
	// once while actions are measured. Zero leaves the load as it is offered,
	// whatever the server's speed, which a measurement needs. A check that
	// only asks whether the actions work sets it: on a disk slower than the
	// load, the waiting writes would otherwise grow until calls time out.
	BackgroundAtOnce int
	// Load and soak (full tier).
	StepDuration        time.Duration
	StepPause           time.Duration // rest between load steps
	MinSamplesP99       int           // actions with fewer samples in a load step are not judged (a p99 needs about 100)
	OverloadDuration    time.Duration
	RecoveryDuration    time.Duration
	SoakDuration        time.Duration
	SoakInterval        time.Duration
	SoakShare           float64 // soak rate as a share of the max sustained rate
	LeakBytesPerRequest float64
	P99Limit            P99Limit
	// Only limits the run to these actions (by name); empty runs them all.
	Only  []string
	Fault Fault
	Log   io.Writer
}

// QuickOptions is the per-pull-request tier: latency, cost and health on
// SQLite with the standard library, in well under a minute.
func QuickOptions() Options {
	return Options{Tier: TierQuick, Engines: []Engine{{Name: "sqlite"}}, Shape: dataset.Standard(), GrowthArtifacts: growthArtifacts,
		Samples: 200, ProfileCalls: 20, LeakBytesPerRequest: 512, MinSamplesP99: 100, P99Limit: func(string, string) (time.Duration, bool) { return 0, false }}
}

// FullOptions adds the load test and the soak, with more samples.
func FullOptions() Options {
	o := QuickOptions()
	o.Tier = TierFull
	o.Samples = 1000
	o.ProfileCalls = 50
	o.StepDuration = 5 * time.Second
	o.StepPause = time.Second
	o.OverloadDuration = 10 * time.Second
	o.RecoveryDuration = 10 * time.Second
	o.SoakDuration = 10 * time.Minute
	o.SoakInterval = 5 * time.Second
	o.SoakShare = 0.5
	return o
}

func (o Options) logf(format string, args ...any) {
	if o.Log != nil {
		fmt.Fprintf(o.Log, format+"\n", args...)
	}
}

func (o Options) selected() []Action {
	all := Actions()
	if len(o.Only) == 0 {
		return all
	}
	want := map[string]bool{}
	for _, n := range o.Only {
		want[n] = true
	}
	var out []Action
	for _, a := range all {
		if want[a.Name] {
			out = append(out, a)
		}
	}
	return out
}
