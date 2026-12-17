package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/budget"
	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/bench/harness"
	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

func (e cmdEnv) gen(args []string) int {
	fs := flag.NewFlagSet("gen", flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	artifacts := fs.Int("artifacts", dataset.Standard().Artifacts, "artifacts in the library")
	if fs.Parse(args) != nil {
		return exitUsage
	}
	dir, err := dataset.CacheDir(e.getenv)
	if err != nil {
		return e.fail(err)
	}
	c, err := dataset.Ensure(e.ctx, dir, dataset.Standard().Scaled(*artifacts))
	if err != nil {
		return e.fail(err)
	}
	m := c.Manifest
	fmt.Fprintf(e.stdout, "%s\n  %d artifacts, %d posts, %d questions, %d replies, %d files, %d machines, %d sessions\n  built in %.1fs (from cache: %v)\n",
		c.DB, m.Counts.Threads, m.Counts.Posts, m.Counts.Questions, m.Counts.Replies, m.Counts.Files, len(m.Machines), len(m.Sessions),
		m.BuildSeconds, !c.Built)
	return exitOK
}

// runFlags are the flags of `cadenza-bench run`.
type runFlags struct {
	tier, engine, out, only, slow, binary, commit string
	samples, artifacts, growth, leak              int
	imageBytes                                    int64
	soak                                          time.Duration
	destructive                                   bool
}

func (e cmdEnv) run(args []string) int {
	f, ok := e.parseRun(args)
	if !ok {
		return exitUsage
	}
	o, err := e.options(f)
	if err != nil {
		fmt.Fprintln(e.stderr, "cadenza-bench run:", err)
		return exitUsage
	}
	defer os.RemoveAll(o.WorkDir)
	r, err := harness.Run(e.ctx, o)
	if err != nil {
		return e.fail(err)
	}
	r.Commit = f.commit
	r.ImageBytes = f.imageBytes
	if f.binary != "" {
		st, err := os.Stat(f.binary)
		if err != nil {
			return e.fail(err)
		}
		r.BinaryBytes = st.Size()
	}
	if f.out != "" {
		if err := result.Write(f.out, r); err != nil {
			return e.fail(err)
		}
	}
	failures := budget.Check(r)
	for _, msg := range failures {
		fmt.Fprintln(e.stderr, "FAIL", msg)
	}
	if len(failures) > 0 {
		return exitFailed
	}
	return exitOK
}

func (e cmdEnv) parseRun(args []string) (runFlags, bool) {
	var f runFlags
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	fs.StringVar(&f.tier, "tier", harness.TierQuick, "quick (every PR) or full (load and soak)")
	fs.StringVar(&f.engine, "engine", "sqlite", "sqlite, postgres (needs CADENZA_TEST_POSTGRES) or both")
	fs.StringVar(&f.out, "o", "", "write the result as JSON to this file")
	fs.StringVar(&f.only, "only", "", "comma-separated action names to measure (default: all)")
	fs.StringVar(&f.slow, "inject-slow", "", "self-test: delay one endpoint, e.g. thread-view=5ms")
	fs.IntVar(&f.leak, "inject-leak", 0, "self-test: leak this many bytes per request")
	fs.StringVar(&f.binary, "server-binary", "", "record this server binary's size")
	fs.Int64Var(&f.imageBytes, "image-bytes", 0, "record this container image size (measured by the caller)")
	fs.StringVar(&f.commit, "commit", "", "commit id to record")
	fs.IntVar(&f.samples, "samples", 0, "timed calls per action (default: the tier's)")
	fs.IntVar(&f.artifacts, "artifacts", dataset.Standard().Artifacts, "artifacts in the library")
	fs.IntVar(&f.growth, "growth", -1, "small library size for the queries-per-action check (0 skips it)")
	fs.DurationVar(&f.soak, "soak", 0, "soak duration (full tier; default 10m)")
	fs.BoolVar(&f.destructive, "destructive-db", false, "allow wiping the postgres database's public schema (a disposable database; or "+harness.DestructiveEnv+"=1)")
	return f, fs.Parse(args) == nil
}

func (e cmdEnv) options(f runFlags) (harness.Options, error) {
	o := harness.QuickOptions()
	if f.tier == harness.TierFull {
		o = harness.FullOptions()
	} else if f.tier != harness.TierQuick {
		return o, fmt.Errorf("unknown tier %q", f.tier)
	}
	engines, err := e.engines(f.engine, f.destructive)
	if err != nil {
		return o, err
	}
	o.Engines = engines
	o.Shape = dataset.Standard().Scaled(f.artifacts)
	if f.growth >= 0 {
		o.GrowthArtifacts = f.growth
	}
	if f.samples > 0 {
		o.Samples = f.samples
	}
	if f.soak > 0 {
		o.SoakDuration = f.soak
	}
	if f.only != "" {
		o.Only = strings.Split(f.only, ",")
	}
	if o.Fault, err = fault(f); err != nil {
		return o, err
	}
	o.P99Limit = budget.P99
	o.LeakBytesPerRequest = budget.LeakBytesPerRequest
	o.Log = e.stderr
	if o.CacheDir, err = dataset.CacheDir(e.getenv); err != nil {
		return o, err
	}
	runs := filepath.Join(filepath.Dir(o.CacheDir), "runs")
	if err := os.MkdirAll(runs, 0o700); err != nil {
		return o, err
	}
	o.WorkDir, err = os.MkdirTemp(runs, "run-")
	return o, err
}

func (e cmdEnv) engines(name string, destructive bool) ([]harness.Engine, error) {
	pg := harness.Engine{Name: "postgres", PostgresURL: e.getenv("CADENZA_TEST_POSTGRES"),
		AllowDestructive: destructive || e.getenv(harness.DestructiveEnv) == "1", Warn: e.stderr}
	switch name {
	case "sqlite":
		return []harness.Engine{{Name: "sqlite"}}, nil
	case "postgres":
		return []harness.Engine{pg}, nil
	case "both":
		if pg.PostgresURL == "" {
			return nil, errors.New("-engine both needs CADENZA_TEST_POSTGRES")
		}
		return []harness.Engine{{Name: "sqlite"}, pg}, nil
	}
	return nil, fmt.Errorf("unknown engine %q", name)
}

func fault(f runFlags) (harness.Fault, error) {
	var out harness.Fault
	if f.slow != "" {
		var err error
		if out, err = harness.ParseSlow(f.slow); err != nil {
			return out, err
		}
	}
	out.LeakBytes = f.leak
	return out, nil
}
