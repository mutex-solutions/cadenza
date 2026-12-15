// Package compare judges a change against main from repeated benchmark runs
// made on the same machine: per action and quantile it applies a one-sided
// Mann-Whitney test to the per-run values, and counts a regression only when
// the change is both significant and large enough to matter. It also checks
// the change's runs against the budgets, and writes the PR comment.
package compare
