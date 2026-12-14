package sizecheck

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// Report is the outcome of a check.
type Report struct {
	Failures []string  // over a limit, or a baselined entry that grew
	Stale    []string  // baseline entries to lower or remove
	Warnings []Measure // over a soft limit
}

// OK reports whether the check passes.
func (r Report) OK() bool { return len(r.Failures) == 0 && len(r.Stale) == 0 }

// Collect measures every Go and TypeScript file in files (paths relative to
// fsys), skipping generated files and test fixtures.
func Collect(fsys fs.FS, files []string, b Baseline, limits Limits) ([]Measure, error) {
	var out []Measure
	for _, name := range files {
		if LanguageOf(name) == Unknown || b.Generated[name] || isFixture(name) {
			continue
		}
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		if IsGenerated(src) {
			continue
		}
		ms, err := MeasureFile(name, src, limits)
		if err != nil {
			return nil, err
		}
		out = append(out, ms...)
	}
	return out, nil
}

// isFixture reports whether a file is test data, which is exempt.
func isFixture(name string) bool {
	for _, dir := range strings.Split(path.Dir(name), "/") {
		if dir == "testdata" || dir == "fixtures" {
			return true
		}
	}
	return false
}

// Check compares measures with the limits and the baseline.
func Check(measures []Measure, b Baseline) Report {
	var r Report
	seen := map[string]bool{}
	for _, m := range measures {
		key := m.Key()
		allowed, listed := b.Entries[key]
		hard := m.Value > m.Limit.Hard
		switch {
		case listed:
			seen[key] = true
			r.checkListed(m, allowed, hard)
		case hard:
			r.Failures = append(r.Failures, fmt.Sprintf("%s: %s, over the limit of %d. %s",
				where(m), amount(m.Metric, m.Value), m.Limit.Hard, fix(m.Metric)))
		case m.Value > m.Limit.Soft:
			r.Warnings = append(r.Warnings, m)
		}
	}
	for key := range b.Entries {
		if !seen[key] {
			r.Stale = append(r.Stale, fmt.Sprintf("%s: in the baseline but no longer exists. Run `make size-baseline`.", key))
		}
	}
	sort.Strings(r.Failures)
	sort.Strings(r.Stale)
	return r
}

func (r *Report) checkListed(m Measure, allowed int, hard bool) {
	switch {
	case m.Value > allowed:
		r.Failures = append(r.Failures, fmt.Sprintf(
			"%s: grew from %d to %s. It is in the size baseline, which may only shrink: split it rather than growing it (limit %d). %s",
			where(m), allowed, amount(m.Metric, m.Value), m.Limit.Hard, fix(m.Metric)))
	case !hard:
		r.Stale = append(r.Stale, fmt.Sprintf("%s: now within the limit (%s). Run `make size-baseline` to drop it from the baseline.",
			where(m), amount(m.Metric, m.Value)))
	case m.Value < allowed:
		r.Stale = append(r.Stale, fmt.Sprintf("%s: shrank from %d to %s. Run `make size-baseline` to lower the baseline.",
			where(m), allowed, amount(m.Metric, m.Value)))
	}
}

func where(m Measure) string {
	if m.Name == "" {
		return m.Path
	}
	return m.Path + " " + m.Name
}

func amount(metric Metric, n int) string {
	if metric == Args {
		return fmt.Sprintf("%d arguments", n)
	}
	return fmt.Sprintf("%d lines", n)
}

func fix(metric Metric) string {
	switch metric {
	case FileLines:
		return "Split it into smaller files named for what they hold."
	case FuncLines:
		return "Extract steps into named functions (or child components)."
	}
	return "Pass a struct or an options object."
}
