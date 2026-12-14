// Package quarantine reads the list of flaky Go tests (ADR-0019: flaky tests
// are quarantined and fixed, never retried forever). A listed test is skipped
// by the CI jobs that gate a merge and run on its own in a job that reports
// but cannot fail the build. Every entry links the issue that tracks its
// fix. The command is `cadenza-check quarantine`.
package quarantine

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

var (
	// testName is a top-level Go test function name.
	testName = regexp.MustCompile(`^Test[A-Za-z0-9_]*$`)
	// issueURL is a GitHub issue link.
	issueURL = regexp.MustCompile(`^https://github\.com/[^/]+/[^/]+/issues/[0-9]+$`)
)

// Entry is one quarantined test.
type Entry struct {
	Test  string
	Issue string
}

// Parse reads lines of `<TestName> <issue URL>`; blank lines and lines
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
		fields := strings.Fields(line)
		if len(fields) != 2 || !testName.MatchString(fields[0]) || !issueURL.MatchString(fields[1]) {
			return nil, fmt.Errorf("line %d: want `TestName https://github.com/<owner>/<repo>/issues/<n>`, got %q", n, line)
		}
		if seen[fields[0]] {
			return nil, fmt.Errorf("line %d: %s is listed twice", n, fields[0])
		}
		seen[fields[0]] = true
		out = append(out, Entry{Test: fields[0], Issue: fields[1]})
	}
	return out, sc.Err()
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
