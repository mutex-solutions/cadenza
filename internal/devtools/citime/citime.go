// Package citime tracks CI time as a budget (ADR-0019: a pull request gets
// all its results in about 10 minutes). It reads recent CI runs as the
// GitHub API lists them and reports the median and slowest wall-clock
// times. The command is `cadenza-check ci-time`.
package citime

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// Budget is how long a pull request's CI may take, start to finish.
const Budget = 10 * time.Minute

// run is the part of a GitHub workflow run this package reads.
type run struct {
	ID         int64     `json:"id"`
	Branch     string    `json:"head_branch"`
	Conclusion string    `json:"conclusion"`
	Started    time.Time `json:"run_started_at"`
	Updated    time.Time `json:"updated_at"`
}

// Run is one finished CI run and how long it took.
type Run struct {
	ID       int64
	Branch   string
	Duration time.Duration
}

// Report sums up recent runs against the budget.
type Report struct {
	Runs   []Run // slowest first
	Median time.Duration
	P90    time.Duration
	Over   int // runs over the budget
}

// Parse reads the body of GET /repos/{owner}/{repo}/actions/workflows/{id}/runs.
// Cancelled and skipped runs say nothing about how long CI takes and are
// left out. A run is timed from its latest attempt's start (run_started_at),
// never from its creation, so a re-run does not count the time between.
func Parse(r io.Reader) ([]Run, error) {
	var body struct {
		Runs []run `json:"workflow_runs"`
	}
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return nil, fmt.Errorf("read the workflow runs: %w", err)
	}
	var out []Run
	for _, wr := range body.Runs {
		if wr.Conclusion != "success" && wr.Conclusion != "failure" {
			continue
		}
		out = append(out, Run{ID: wr.ID, Branch: wr.Branch, Duration: wr.Updated.Sub(wr.Started)})
	}
	return out, nil
}

// Summarize computes the median, the 90th percentile (nearest rank) and how
// many runs went over the budget.
func Summarize(runs []Run, budget time.Duration) Report {
	sorted := append([]Run(nil), runs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Duration > sorted[j].Duration })
	rep := Report{Runs: sorted}
	if len(sorted) == 0 {
		return rep
	}
	asc := make([]time.Duration, len(sorted))
	for i, r := range sorted {
		asc[len(sorted)-1-i] = r.Duration
		if r.Duration > budget {
			rep.Over++
		}
	}
	mid := len(asc) / 2
	rep.Median = asc[mid]
	if len(asc)%2 == 0 {
		rep.Median = (asc[mid-1] + asc[mid]) / 2
	}
	rank := (len(asc)*9 + 9) / 10 // ceil(0.9 n)
	rep.P90 = asc[rank-1]
	return rep
}

// OverBudget reports whether the typical run is slower than the budget.
func (r Report) OverBudget(budget time.Duration) bool {
	return r.Median > budget
}

// Markdown renders the report for a job summary.
func (r Report) Markdown(budget time.Duration, slowest int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### CI time (budget %s, ADR-0019)\n\n", budget)
	if len(r.Runs) == 0 {
		b.WriteString("No finished pull request runs to measure.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "%d runs: median **%s**, 90th percentile %s, %d over budget.\n\n",
		len(r.Runs), r.Median.Round(time.Second), r.P90.Round(time.Second), r.Over)
	b.WriteString("| Run | Branch | Wall-clock |\n|---|---|---|\n")
	for i, run := range r.Runs {
		if i == slowest {
			break
		}
		fmt.Fprintf(&b, "| %d | %s | %s |\n", run.ID, run.Branch, run.Duration.Round(time.Second))
	}
	return b.String()
}
