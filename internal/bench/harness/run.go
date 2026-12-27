package harness

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// Run runs the suite on every engine in o.
func Run(ctx context.Context, o Options) (result.Run, error) {
	r := result.Run{Schema: result.Schema, Tier: o.Tier, Started: time.Now().UTC().Format(time.RFC3339),
		Machine: result.Machine{GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU()}}
	for _, name := range o.Only {
		if _, ok := byName(name); !ok {
			return r, fmt.Errorf("unknown benchmark action %q", name)
		}
	}
	for _, eng := range o.Engines {
		e, err := runEngine(ctx, o, eng)
		if err != nil {
			return r, fmt.Errorf("%s: %w", eng.Name, err)
		}
		if o.GrowthArtifacts > 0 {
			if e.Growth, err = queryGrowth(ctx, o, eng, e); err != nil {
				return r, fmt.Errorf("%s query growth: %w", eng.Name, err)
			}
		}
		r.Engines = append(r.Engines, e)
	}
	return r, nil
}

type session struct {
	env  *Env
	w    *World
	base counts
}

func open(ctx context.Context, o Options, eng Engine, name string) (*session, error) {
	dir := filepath.Join(o.WorkDir, eng.Name+"-"+name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	for _, a := range o.selected() {
		if a.Name == "first-share" && o.Samples+warmCalls+o.ProfileCalls+1 > 20 {
			eng.withPublishers = true
		}
	}
	env, err := Start(ctx, eng, o.Shape, o.CacheDir, dir, o.Fault)
	if err != nil {
		return nil, err
	}
	w, err := NewWorld(ctx, NewClient(env.URL), env.Manifest)
	if err == nil {
		w.publishers = env.publishers
		_, err = w.stream(ctx) // open before the baseline: it stays open all run
	}
	if err != nil {
		env.Close()
		return nil, err
	}
	return &session{env: env, w: w, base: snapshot(w.c, env.Counter)}, nil
}

func (s *session) close() {
	s.w.Close()
	s.w.c.CloseIdle()
	s.env.Close()
}

func runEngine(ctx context.Context, o Options, eng Engine) (result.Engine, error) {
	o.logf("%s: preparing %d artifacts", eng.Name, o.Shape.Artifacts)
	s, err := open(ctx, o, eng, "main")
	if err != nil {
		return result.Engine{}, err
	}
	defer s.close()
	actions := o.selected()
	o.logf("%s: ready (startup %v); profiling %d actions", eng.Name, s.env.Startup.Round(time.Millisecond), len(actions))
	costs := map[string]*result.Cost{}
	for _, a := range actions {
		c, err := profile(ctx, s.env, s.w, a, o.ProfileCalls)
		if err != nil {
			return result.Engine{}, fmt.Errorf("profile: %w", err)
		}
		costs[a.Name] = c
	}
	s.env.Counter.ResetSlow()
	e := result.Engine{Name: eng.Name, Dataset: datasetOf(s.env)}
	e.Actions, e.Stalls = measure(ctx, s.w, actions, costs, o)
	if o.Tier == TierFull {
		if err := s.w.giveEveryAgentThreads(ctx, loadThreads); err != nil {
			return result.Engine{}, fmt.Errorf("threads for the load test: %w", err)
		}
		all := Actions()
		e.Load = loadTest(ctx, s.w, eng.Name, all, o)
		if e.Load.MaxSustainedRPS > 0 && o.SoakDuration > 0 {
			o.logf("%s: soak at %.0f rps for %v", eng.Name, e.Load.MaxSustainedRPS*o.SoakShare, o.SoakDuration)
			e.Soak = soak(ctx, s.w, all, e.Load.MaxSustainedRPS*o.SoakShare, o)
			o.logf("  soak: p50 %.1f, p99 %.1f ms%s", e.Soak.Latency.P50, e.Soak.Latency.P99, stallNote(e.Soak.Stalls))
		}
	}
	e.Health = health(s, o)
	return e, nil
}

// measure probes each action while the expected background load runs, and
// reports what stalled meanwhile.
func measure(ctx context.Context, w *World, actions []Action, costs map[string]*result.Cost, o Options) ([]result.Action, result.Stalls) {
	bg := newOpenLoop(w, mix(Actions()))
	if o.BackgroundAtOnce > 0 {
		bg.room = o.BackgroundAtOnce
	}
	watch := watchStalls()
	bgCtx, stop := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		bg.run(bgCtx, ExpectedRPS(bg.mix), 24*time.Hour)
		close(stopped)
	}()
	var out []result.Action
	slowest := 0.0
	for _, a := range actions {
		r := probe(ctx, w, a, o.Samples)
		if a.Name != "login" { // slow on purpose
			slowest = max(slowest, r.Latency.Max)
		}
		r.Cost = costs[a.Name]
		o.logf("  %-18s p50 %7.2f  p95 %7.2f  p99 %7.2f ms  (n=%d, errors %d)%s", r.Name, r.Latency.P50, r.Latency.P95,
			r.Latency.P99, r.Latency.N, r.Errors, skippedNote(r.Skipped))
		out = append(out, r)
	}
	stop()
	<-stopped
	stalls := watch.done(bg, slowest)
	if note := stallNote(stalls); note != "" {
		o.logf("  while measuring%s", note)
	}
	return out, stalls
}

func skippedNote(s string) string {
	if s == "" {
		return ""
	}
	return "  skipped: " + s
}

func health(s *session, o Options) result.Health {
	now, ok := settle(s.w.c, s.env.Counter, s.base)
	h := result.Health{StartupMs: float64(s.env.Startup.Microseconds()) / 1000, GoroutinesBaseline: s.base.goroutines,
		GoroutinesAfter: now.goroutines, ConnsBaseline: s.base.conns, ConnsAfter: now.conns, Settled: ok,
		HeapAfterMB: heapMB(), SlowQueries: s.env.Counter.Slow(10)}
	o.logf("  health: startup %.0f ms, goroutines %d → %d, db conns %d → %d, settled %v, heap %.1f MB",
		h.StartupMs, h.GoroutinesBaseline, h.GoroutinesAfter, h.ConnsBaseline, h.ConnsAfter, h.Settled, h.HeapAfterMB)
	return h
}

func datasetOf(env *Env) result.Dataset {
	c := env.Dataset
	return result.Dataset{Artifacts: c.Threads, Posts: c.Posts, Questions: c.Questions, Replies: c.Replies, Files: c.Files,
		Machines: len(env.Manifest.Machines), Sessions: len(env.Manifest.Sessions), Copies: c.Copies, Cached: c.Cached, BuildSeconds: c.BuildSeconds}
}

// queryGrowth profiles every action on a small library and compares its
// queries per call with the standard library's.
func queryGrowth(ctx context.Context, o Options, eng Engine, large result.Engine) ([]result.Growth, error) {
	small := o
	small.Shape = o.Shape.Scaled(o.GrowthArtifacts)
	o.logf("%s: queries per action on %d artifacts", eng.Name, o.GrowthArtifacts)
	s, err := open(ctx, small, eng, "growth")
	if err != nil {
		return nil, err
	}
	defer s.close()
	var out []result.Growth
	for _, a := range large.Actions {
		action, ok := byName(a.Name)
		if !ok || a.Cost == nil {
			continue
		}
		c, err := profile(ctx, s.env, s.w, action, o.ProfileCalls)
		if err != nil {
			return nil, err
		}
		out = append(out, result.Growth{Action: a.Name, SmallLibrary: o.GrowthArtifacts, Small: c.Queries, Large: a.Cost.Queries})
	}
	return out, nil
}

func byName(name string) (Action, bool) {
	for _, a := range Actions() {
		if a.Name == name {
			return a, true
		}
	}
	return Action{}, false
}
