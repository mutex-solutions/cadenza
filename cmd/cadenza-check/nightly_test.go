package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNightlyVerdict(t *testing.T) {
	dir := t.TempDir()
	jobs, details := filepath.Join(dir, "jobs.json"), filepath.Join(dir, "details.md")
	body := `{"jobs":[{"name":"iOS","status":"completed","conclusion":"cancelled","runner_id":0}]}`
	if err := os.WriteFile(jobs, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	for attempt, want := range map[string]string{"1": "verdict=retry\n", "3": "verdict=report\n"} {
		code, out, errOut := cmd("nightly", "-jobs", jobs, "-attempt", attempt, "-details", details)
		if code != 0 || out != want {
			t.Fatalf("attempt %s: code %d, out %q, err %q, want %q", attempt, code, out, errOut, want)
		}
		if got, err := os.ReadFile(details); err != nil || !strings.HasPrefix(string(got), "- iOS: no runner was free (attempt "+attempt+" of 3)") {
			t.Fatalf("details = %q, %v", got, err)
		}
	}
	if code, out, _ := cmd("nightly", "-jobs", jobs, "-attempt", "0"); code != 1 || out != "" {
		t.Fatalf("attempt 0: code %d, out %q", code, out)
	}
	if code, out, _ := cmd("nightly", "-jobs", filepath.Join(dir, "missing")); code != 1 || out != "" {
		t.Fatalf("no jobs file: code %d, out %q", code, out)
	}
}

// TestNightlyReportScript runs scripts/nightly-report.sh with a gh that only
// writes down what it is asked.
func TestNightlyReportScript(t *testing.T) {
	const (
		starved = `{"jobs":[{"name":"iOS","status":"completed","conclusion":"cancelled","runner_id":0}]}`
		failed  = `{"jobs":[{"name":"iOS","status":"completed","conclusion":"failure","runner_id":5}]}`
		green   = `{"jobs":[{"name":"iOS","status":"completed","conclusion":"success","runner_id":5}]}`
	)
	for _, tc := range []struct {
		name, jobs, attempt, issue string
		want                       string // the call that changes something, "" for none
		never                      string
	}{
		{"no runner starts it again", starved, "1", "420", "workflow run macos.yml --ref main -f attempt=2", "issue"},
		{"no runner in the last attempt opens an issue", starved, "3", "", "issue create --title Nightly macOS and iOS run failed", "workflow"},
		{"a failure opens an issue", failed, "1", "", "issue create", "workflow"},
		{"a failure comments on the open issue", failed, "1", "420", "issue comment 420", "issue create"},
		{"a green night closes the issue", green, "2", "420", "issue close 420", "workflow"},
		{"a green night without an issue does nothing", green, "1", "", "", "issue close"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			calls, jobs := filepath.Join(dir, "calls"), filepath.Join(dir, "jobs.json")
			gh := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$CALLS\"\nif [ \"$1 $2\" = 'issue list' ]; then printf '%s' \"$ISSUE\"; fi\n"
			if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0o700); err != nil { //nolint:gosec // the fake gh has to be executable
				t.Fatal(err)
			}
			if err := os.WriteFile(jobs, []byte(tc.jobs), 0o600); err != nil {
				t.Fatal(err)
			}
			c := exec.CommandContext(t.Context(), "sh", "scripts/nightly-report.sh", jobs)
			c.Dir = "../.."
			c.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "CALLS="+calls, "ISSUE="+tc.issue, "ATTEMPT="+tc.attempt,
				"RUN_URL=https://example.com/run/1", "GITHUB_SHA=abc", "GITHUB_REF_NAME=main")
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			raw, err := os.ReadFile(calls)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			got := string(raw)
			if !strings.Contains(got, tc.want) || strings.Contains(got, tc.never) {
				t.Errorf("gh was asked:\n%s\nwant %q, never %q", got, tc.want, tc.never)
			}
		})
	}
}

// A night that could not be started again must not end without a word: no
// later attempt will report it.
func TestNightlyReportsWhenItCannotStartAgain(t *testing.T) {
	dir := t.TempDir()
	calls, jobs := filepath.Join(dir, "calls"), filepath.Join(dir, "jobs.json")
	gh := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$CALLS\"\n[ \"$1 $2\" != 'workflow run' ]\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0o700); err != nil { //nolint:gosec // the fake gh has to be executable
		t.Fatal(err)
	}
	body := `{"jobs":[{"name":"iOS","status":"completed","conclusion":"cancelled","runner_id":0}]}`
	if err := os.WriteFile(jobs, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	c := exec.CommandContext(t.Context(), "sh", "scripts/nightly-report.sh", jobs)
	c.Dir = "../.."
	c.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "CALLS="+calls, "ATTEMPT=1",
		"RUN_URL=https://example.com/run/1", "GITHUB_SHA=abc", "GITHUB_REF_NAME=main")
	out, _ := c.CombinedOutput() // whether the job ends red is not the point
	raw, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"issue create", "It could not be started again."} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("GitHub refused the new start: want %q, gh was asked:\n%s\n%s", want, raw, out)
		}
	}
}

// TestNightlyWorkflowReports keeps the parts of macos.yml the script relies on.
func TestNightlyWorkflowReports(t *testing.T) {
	raw, err := os.ReadFile("../../.github/workflows/macos.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"scripts/nightly-report.sh", "ATTEMPT: ${{ inputs.attempt || '1' }}", "actions: write", "issues: write",
		// Only the nightly on main and its new starts: a run on another branch says nothing about main's issue.
		"if: ${{ always() && github.ref == 'refs/heads/main' && (github.event_name == 'schedule' || inputs.attempt != '') }}"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("macos.yml: missing %q", want)
		}
	}
}
