// Package quarantine reads the list of flaky Go tests (ADR-0019: flaky tests
// are quarantined and fixed, never retried forever). A listed test is skipped
// by the CI jobs that gate a merge and run on its own in a job that reports
// but cannot fail the build. Every entry has the date it was added and links
// the issue that tracks its fix; a nightly check fails when an entry is older
// than MaxAge or its issue was closed. The command is `cadenza-check quarantine`.
package quarantine

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
)

// MaxAge is how long a test may stay quarantined: by then it is fixed, or
// deleted, or the decision is made again with a fresh date.
const MaxAge = 30 * 24 * time.Hour

// dateLayout is the date format of an entry.
const dateLayout = "2006-01-02"

var (
	// testName is a top-level Go test function name.
	testName = regexp.MustCompile(`^Test[A-Za-z0-9_]*$`)
	// issueURL is a GitHub issue link.
	issueURL = regexp.MustCompile(`^https://github\.com/[^/]+/[^/]+/issues/[0-9]+$`)
)

// Entry is one quarantined test.
type Entry struct {
	Test  string
	Added time.Time
	Issue string
}

// Parse reads lines of `<TestName> <YYYY-MM-DD added> <issue URL>`; blank lines and lines
// starting with # are skipped. An entry without an issue link is an error:
// a quarantined test must have someone fixing it.
func Parse(r io.Reader) ([]Entry, error) {
	var out []Entry
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		e, err := parseEntry(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		if seen[e.Test] {
			return nil, fmt.Errorf("line %d: %s is listed twice", n, e.Test)
		}
		seen[e.Test] = true
		out = append(out, e)
	}
	return out, sc.Err()
}

// parseEntry reads one non-blank, non-comment line.
func parseEntry(line string) (Entry, error) {
	fields := strings.Fields(line)
	if len(fields) != 3 || !testName.MatchString(fields[0]) || !issueURL.MatchString(fields[2]) {
		return Entry{}, fmt.Errorf("want `TestName YYYY-MM-DD https://github.com/<owner>/<repo>/issues/<n>`, got %q", line)
	}
	added, err := time.Parse(dateLayout, fields[1])
	if err != nil {
		return Entry{}, fmt.Errorf("%q is not a date (YYYY-MM-DD)", fields[1])
	}
	return Entry{Test: fields[0], Added: added, Issue: fields[2]}, nil
}

// Expired returns the entries quarantined for longer than maxAge at now,
// as sentences.
func Expired(entries []Entry, now time.Time, maxAge time.Duration) []string {
	var out []string
	for _, e := range entries {
		if age := now.Sub(e.Added); age > maxAge {
			out = append(out, fmt.Sprintf("%s has been quarantined since %s (over %d days); fix it or decide again (%s)",
				e.Test, e.Added.Format(dateLayout), int(maxAge.Hours()/24), e.Issue))
		}
	}
	return out
}

// Pattern is the `go test -run` / `-skip` pattern that matches exactly the
// listed top-level tests, in every package, or "" when none are listed.
func Pattern(entries []Entry) string {
	if len(entries) == 0 {
		return ""
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Test
	}
	sort.Strings(names)
	return "^(" + strings.Join(names, "|") + ")$"
}
