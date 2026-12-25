package app

import (
	"os"
	"strings"
	"testing"
)

func TestSeveralAgentsAreTestedEveryNight(t *testing.T) {
	const name = "e2e-together.yml"
	requireAll(t, name, readWorkflow(t, name), "\n  schedule:\n    - cron: ")
	jobs := workflowJobs(t, name)
	requireAll(t, name+" together", jobs["together"], "run: scripts/e2e-together.sh\n")
	requireAll(t, name+" report", jobs["report"], "needs: together\n", "always()")
	requireNone(t, name+" together", jobs["together"], "continue-on-error", "\n    if:")
	if _, err := os.Stat("../../scripts/e2e-together.sh"); err != nil {
		t.Error(err)
	}
}

// A new minor is tested with several agents and on a used server before its tag.
func TestANewMinorNamesItsRehearsals(t *testing.T) {
	for _, page := range []string{"RELEASING.md", ".claude/skills/release/SKILL.md"} {
		text, err := os.ReadFile("../../" + page)
		if err != nil {
			t.Fatal(err)
		}
		_, minor, _ := strings.Cut(string(text), "\n## Start a new minor\n")
		minor, _, _ = strings.Cut(minor, "\n## ")
		requireAll(t, page+": Start a new minor", minor, "scripts/e2e-together.sh", "scripts/upgrade-rehearsal.sh")
	}
}

// Each nightly workflow speaks of itself: its own issue, and its own run when it starts again.
func TestANightlyRunReportsItself(t *testing.T) {
	const gh = `case "$1" in api) echo "$JOBS" ;; *) echo "$*" >> "$CALLS"; [ "$2" != list ] || echo "$OPEN" ;; esac`
	const jobs = `{"jobs": [{"name": "Tests", "status": "completed", "conclusion": "`
	for _, w := range []struct{ file, title string }{
		{"macos.yml", "Nightly macOS and iOS run failed"},
		{"e2e-together.yml", "Nightly tests with several agents failed"},
	} {
		env := []string{"ATTEMPT=1", "GITHUB_REF_NAME=main", "GITHUB_SHA=abc", "RUN_URL=https://run", "GITHUB_RUN_ID=1"}
		if w.file != "macos.yml" {
			requireAll(t, w.file, workflowJobs(t, w.file)["report"], "WORKFLOW: "+w.file+"\n", "TITLE: "+w.title+"\n")
			env = append(env, "WORKFLOW="+w.file, "TITLE="+w.title)
		}
		for _, c := range []struct{ what, conclusion, open, want string }{
			{"a failure", `failure", "runner_id": 1}]}`, "", "issue create --title " + w.title + " "},
			{"a failure with an open issue", `failure", "runner_id": 1}]}`, "7", "issue comment 7 "},
			{"a pass with an open issue", `success", "runner_id": 1}]}`, "7", "issue close 7 "},
			{"no free runner", `cancelled", "runner_id": 0}]}`, "", "workflow run " + w.file + " --ref main -f attempt=2"},
		} {
			calls, err := runStep(t, w.file, "report", "Start again, or open, update or close the issue", map[string]string{"gh": gh},
				append(env, "RUNNER_TEMP="+t.TempDir(), "JOBS="+jobs+c.conclusion, "OPEN="+c.open)...)
			if err != nil || !strings.Contains(calls, c.want) {
				t.Errorf("%s, %s: want the call %q, got %v and\n%s", w.file, c.what, c.want, err, calls)
			}
		}
	}
}
