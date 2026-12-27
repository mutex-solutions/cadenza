package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/harness"
)

func (e cmdEnv) mcp(args []string) int {
	var m harness.MCPOptions
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	engine := fs.String("engine", "sqlite", "sqlite, postgres or both")
	destructive := fs.Bool("destructive-db", false, "allow wiping a disposable postgres database")
	fs.IntVar(&m.Agents, "agents", 64, "active sessions")
	fs.IntVar(&m.Waiters, "waiters", 100, "additional sessions holding waits")
	fs.IntVar(&m.Rate, "rate", 50, "minimum calls/s required at p99 <= 500 ms without errors")
	fs.IntVar(&m.MaxRate, "max-rate", 0, "double the rate until failure or this ceiling (default: fixed rate)")
	fs.DurationVar(&m.Step, "step", 5*time.Second, "duration at each rate")
	if fs.Parse(args) != nil {
		return exitUsage
	}
	if m.MaxRate == 0 {
		m.MaxRate = m.Rate
	}
	if m.Agents <= 0 || m.Waiters < 0 || m.Rate <= 0 || m.MaxRate < m.Rate || m.MaxRate > 50000 || m.Step < time.Second {
		fmt.Fprintln(e.stderr, "-agents must be positive, -waiters nonnegative, 0 < rate <= max-rate <= 50000, step >= 1s")
		return exitUsage
	}
	o, err := e.options(runFlags{tier: harness.TierQuick, engine: *engine, artifacts: 100, destructive: *destructive})
	if err != nil {
		return e.fail(err)
	}
	defer os.RemoveAll(o.WorkDir)
	code := exitOK
	for _, eng := range o.Engines {
		good, err := harness.MCPLoad(e.ctx, eng, o, m)
		if err != nil {
			return e.fail(err)
		}
		fmt.Fprintf(e.stdout, "%s: highest passing MCP rate %d/s (required %d/s)\n", eng.Name, good, m.Rate)
		if good < m.Rate {
			code = exitFailed
		}
	}
	return code
}
