package compare

import (
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// Marker identifies the benchmark comment, so CI updates it instead of
// adding a new one on every push.
const Marker = "<!-- cadenza-bench -->"

var p99Guards = fmt.Sprintf("What guards p99: its budget, checked on every run (⛔ fails, here too), and the nightly full tier, "+
	"which fails and opens an issue when an action's p99, allowing for the runner's speed, is above every one of the last %d nights "+
	"and at least %.0f%% and %.0f ms above their median two nights running.", TailNights, 100*TailThreshold.Relative, TailThreshold.AbsoluteMs)

// Markdown renders the report as the PR comment.
func (r Report) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n### Server benchmarks (%s tier)\n\n", Marker, r.Head.Tier)
	b.WriteString(r.verdict() + "\n\n")
	if r.BaseRuns > 0 {
		fmt.Fprintf(&b, "Main and this PR ran %d and %d times, alternating on the same runner. Each cell is the median over runs, "+
			"main → PR. A change fails only when a one-sided Mann-Whitney test over the runs is significant (p < 0.05) "+
			"and it is large: p50 +15%% and +0.2 ms, p95 +20%% and +0.5 ms. A p99 change (+30%% and +1 ms) is marked "+
			"but does not fail here: five runs of 200 calls cannot judge the tail reliably. %s"+
			" Budgets are in `internal/bench/budget`.\n\n", r.BaseRuns, r.HeadRuns, p99Guards)
	} else if r.TailNights > 0 {
		fmt.Fprintf(&b, "Tonight's p99 is compared with the last %d nights. %s\n\n", r.TailNights, p99Guards)
	} else {
		fmt.Fprintf(&b, "Main has no benchmark to compare with yet; this PR ran %d times and is checked against the budgets only.\n\n", r.HeadRuns)
	}
	r.latencyTable(&b)
	r.notes(&b)
	r.knownIssues(&b)
	r.skipped(&b)
	r.healthTable(&b)
	return b.String()
}

func (r Report) notes(b *strings.Builder) {
	for _, n := range r.Notes {
		fmt.Fprintf(b, "ℹ️ %s; p99 is reported, not gated, in the quick tier.\n\n", n)
	}
	for _, n := range r.NotCompared {
		fmt.Fprintf(b, "ℹ️ %s.\n\n", n)
	}
	for _, w := range r.TailWatch {
		fmt.Fprintf(b, "👀 %s.\n\n", w)
	}
}

// knownIssues lists errors that do not fail the build because an open issue
// already tracks them.
func (r Report) knownIssues(b *strings.Builder) {
	for _, e := range r.Head.Engines {
		for _, a := range e.Actions {
			if a.KnownIssue != "" && a.Errors > 0 {
				fmt.Fprintf(b, "⚠️ %s: %s failed %d times (%s); known issue %s.\n\n", e.Name, a.Name, a.Errors, a.FirstError, a.KnownIssue)
			}
		}
	}
}

func (r Report) skipped(b *strings.Builder) {
	for _, e := range r.Head.Engines {
		for _, a := range e.Actions {
			if a.Skipped != "" {
				fmt.Fprintf(b, "⏭️ %s: %s not measured: %s.\n\n", e.Name, a.Name, a.Skipped)
			}
		}
	}
}

func (r Report) verdict() string {
	if len(r.Failures) == 0 {
		return "✅ No regressions; every action is within budget."
	}
	var b strings.Builder
	b.WriteString("❌ **Failed:**\n")
	for _, f := range r.Failures {
		b.WriteString("- " + f + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (r Report) latencyTable(b *strings.Builder) {
	b.WriteString("| Engine | Action | p50 (ms) | p95 (ms) | p99 (ms) | Budget p50 / p95 / p99 |\n|---|---|---|---|---|---|\n")
	for _, row := range r.Rows {
		budgetCell := "none"
		if c := row.Cells["p99"]; c.HasBudgetRow {
			budgetCell = fmt.Sprintf("%s / %s / %s", num(row.Cells["p50"].BudgetMs), num(row.Cells["p95"].BudgetMs), num(c.BudgetMs))
		}
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s | %s |\n", row.Engine, row.Action,
			cell(row.Cells["p50"]), cell(row.Cells["p95"]), cell(row.Cells["p99"]), budgetCell)
	}
	b.WriteString("\n")
}

// cell is "18 → 24 (+33%)", marked when it regressed, improved or is over budget.
func cell(c Cell) string {
	s := num(c.HeadMs)
	if c.HasBaseline {
		s = fmt.Sprintf("%s → %s (%+.0f%%)", num(c.BaseMs), num(c.HeadMs), 100*c.Change)
	}
	switch {
	case c.Regression:
		s = "**" + s + "** 🔺"
	case c.Improvement:
		s += " ▽"
	}
	if c.OverBudget {
		s += " ⛔"
	}
	return s
}

func num(v float64) string {
	switch {
	case v >= 100:
		return fmt.Sprintf("%.0f", v)
	case v >= 10:
		return fmt.Sprintf("%.1f", v)
	default:
		return fmt.Sprintf("%.2f", v)
	}
}

func (r Report) healthTable(b *strings.Builder) {
	b.WriteString("<details><summary>Server health and cost per call</summary>\n\n")
	for _, e := range r.Head.Engines {
		h := e.Health
		fmt.Fprintf(b, "**%s** on %d artifacts, %d posts, %d machines, %d sessions, %d received copies. Startup %.0f ms; goroutines %d → %d and database "+
			"connections %d → %d after load (settled: %v); heap %.1f MB.\n\n", e.Name, e.Dataset.Artifacts, e.Dataset.Posts,
			e.Dataset.Machines, e.Dataset.Sessions, e.Dataset.Copies, h.StartupMs, h.GoroutinesBaseline, h.GoroutinesAfter, h.ConnsBaseline,
			h.ConnsAfter, h.Settled, h.HeapAfterMB)
		costTable(b, e)
		loadSection(b, e)
	}
	if r.Head.BinaryBytes > 0 {
		fmt.Fprintf(b, "Server binary: %.1f MB.\n\n", float64(r.Head.BinaryBytes)/(1<<20))
	}
	b.WriteString("</details>\n")
}

func costTable(b *strings.Builder, e result.Engine) {
	grew := map[string]string{}
	for _, g := range e.Growth {
		grew[g.Action] = fmt.Sprintf("%.1f", g.Small)
	}
	b.WriteString("| Action | Queries / call | Queries on the small library | Allocated KB / call | CPU µs / call |\n|---|---|---|---|---|\n")
	for _, a := range e.Actions {
		if a.Cost == nil {
			continue
		}
		small := grew[a.Name]
		if small == "" {
			small = "–"
		}
		fmt.Fprintf(b, "| %s | %.1f | %s | %.1f | %.0f |\n", a.Name, a.Cost.Queries, small, a.Cost.AllocBytes/1024, a.Cost.CPUMicros)
	}
	b.WriteString("\n")
}

func loadSection(b *strings.Builder, e result.Engine) {
	if l := e.Load; l != nil {
		fmt.Fprintf(b, "Load: expected %.0f requests/s; sustained %.0f/s with every action within its p99 budget. "+
			"At twice that (%.0f/s): %.0f/s served, %d errors, p99 %.0f ms (graceful: %v). Recovery at %.0f/s: worst %s at %.2f× budget "+
			"(recovered: %v, windows: %d).\n\n", l.ExpectedRPS, l.MaxSustainedRPS, l.Overload.OfferedRPS, l.Overload.AchievedRPS, l.Overload.Errors,
			l.Overload.P99Ms, l.Graceful, l.Recovery.OfferedRPS, l.Recovery.Worst, l.Recovery.WorstRatio, l.Recovered, l.RecoveryWindows)
	}
	if s := e.Soak; s != nil {
		fmt.Fprintf(b, "Soak: %.0f s at %.0f requests/s; heap %.1f → %.1f MB, growth %.0f bytes per request (R² %.2f; leak: %v).\n\n",
			s.Seconds, s.RPS, s.HeapStartMB, s.HeapEndMB, s.BytesPerRequest, s.Fit.R2, s.Leak)
	}
	for _, q := range e.Health.SlowQueries {
		fmt.Fprintf(b, "- slow query (%d× over the threshold, worst %.0f ms): `%s`\n", q.Count, q.MaxMs, q.SQL)
	}
}
