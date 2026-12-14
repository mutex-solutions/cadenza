package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/mutex-solutions/cadenza/internal/bench/compare"
	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

func (e cmdEnv) compare(args []string) int {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	base := fs.String("base", "", "glob of main's result files (may match nothing)")
	head := fs.String("head", "", "glob of this change's result files")
	md := fs.String("md", "", "write the PR comment (Markdown) to this file")
	health := fs.String("health", "", "glob of untimed runs of this change with the one-off checks (query growth, sizes)")
	minRuns := fs.Int("min-runs", 1, "fail when a side has fewer result files than this (lost runs)")
	baseRequired := fs.Bool("base-required", false, "main has a benchmark: its runs must be there too")
	binary := fs.Int64("binary-bytes", 0, "size of the change's release server binary (web app embedded), checked against its budget")
	history := fs.String("history", "", "glob of previous nights' full-tier results: fail on a p99 regression since then")
	if fs.Parse(args) != nil || *head == "" {
		fmt.Fprintln(e.stderr, "usage: cadenza-bench compare -base 'base-*.json' -head 'head-*.json' [-md comment.md]")
		return exitUsage
	}
	baseRuns, err := readRuns(*base)
	if err != nil {
		return e.fail(err)
	}
	headRuns, err := readRuns(*head)
	if err != nil {
		return e.fail(err)
	}
	if len(headRuns) == 0 {
		return e.fail(fmt.Errorf("no result files match %q", *head))
	}
	historyRuns, err := readRuns(*history)
	if err != nil {
		return e.fail(err)
	}
	healthRuns, err := readRuns(*health)
	if err != nil {
		return e.fail(err)
	}
	r := compare.Judge(compare.Inputs{Base: baseRuns, Head: headRuns, Health: healthRuns, MinRuns: *minRuns,
		BaseRequired: *baseRequired, BinaryBytes: *binary, History: historyRuns})
	text := r.Markdown()
	if *md != "" {
		if err := os.WriteFile(*md, []byte(text), 0o600); err != nil {
			return e.fail(err)
		}
	}
	fmt.Fprint(e.stdout, text)
	if len(r.Failures) > 0 {
		return exitFailed
	}
	return exitOK
}

func readRuns(glob string) ([]result.Run, error) {
	if glob == "" {
		return nil, nil
	}
	paths, err := filepath.Glob(glob)
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var runs []result.Run
	for _, p := range paths {
		r, err := result.Read(p)
		if err != nil {
			return nil, err
		}
		runs = append(runs, r)
	}
	return runs, nil
}
