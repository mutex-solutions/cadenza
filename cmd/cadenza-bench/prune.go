package main

import (
	"flag"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
)

// prune drops cached data sets no run used recently, so a cache that CI saves
// and restores does not grow with every schema change.
func (e cmdEnv) prune(args []string) int {
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	unused := fs.Duration("unused-for", 2*time.Hour, "remove data sets not used for this long")
	if fs.Parse(args) != nil {
		return exitUsage
	}
	dir, err := dataset.CacheDir(e.getenv)
	if err != nil {
		return e.fail(err)
	}
	removed, err := dataset.Prune(dir, *unused, time.Now())
	if err != nil {
		return e.fail(err)
	}
	for _, name := range removed {
		fmt.Fprintln(e.stdout, "removed", name)
	}
	return exitOK
}
