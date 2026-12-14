package citime

import (
	"strings"
	"testing"
	"time"
)

const runsJSON = `{"total_count": 4, "workflow_runs": [
 {"id": 1, "head_branch": "a", "conclusion": "success", "run_started_at": "2026-12-14T10:00:00Z", "updated_at": "2026-12-14T10:05:00Z"},
 {"id": 2, "head_branch": "b", "conclusion": "failure", "run_started_at": "2026-12-14T10:00:00Z", "updated_at": "2026-12-14T10:20:00Z"},
 {"id": 3, "head_branch": "c", "conclusion": "cancelled", "run_started_at": "2026-12-14T10:00:00Z", "updated_at": "2026-12-14T11:00:00Z"},
 {"id": 4, "head_branch": "d", "conclusion": "success", "run_started_at": "2026-12-14T10:00:00Z", "updated_at": "2026-12-14T10:08:00Z"}
]}`

func TestParseLeavesOutCancelledRuns(t *testing.T) {
	runs, err := Parse(strings.NewReader(runsJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 || runs[1].Duration != 20*time.Minute || runs[1].Branch != "b" {
		t.Fatalf("got %+v", runs)
	}
	if _, err := Parse(strings.NewReader("not json")); err == nil {
		t.Fatal("want an error for a body that is not JSON")
	}
}

// A re-run is timed from its own attempt's start, not the run's creation.
func TestParseTimesTheLatestAttempt(t *testing.T) {
	rerun := `{"workflow_runs": [{"id": 9, "head_branch": "r", "conclusion": "success", "run_attempt": 2,
	 "created_at": "2026-12-14T08:00:00Z", "run_started_at": "2026-12-14T10:00:00Z", "updated_at": "2026-12-14T10:04:00Z"}]}`
	runs, err := Parse(strings.NewReader(rerun))
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Duration != 4*time.Minute {
		t.Fatalf("got %+v, want one run of 4m", runs)
	}
}

func TestSummarize(t *testing.T) {
	runs, err := Parse(strings.NewReader(runsJSON))
	if err != nil {
		t.Fatal(err)
	}
	rep := Summarize(runs, Budget)
	if rep.Median != 8*time.Minute || rep.P90 != 20*time.Minute || rep.Over != 1 {
		t.Fatalf("median %s, p90 %s, over %d", rep.Median, rep.P90, rep.Over)
	}
	if rep.Runs[0].ID != 2 {
		t.Fatalf("slowest first: %+v", rep.Runs)
	}
	if rep.OverBudget(Budget) {
		t.Fatal("a median of 8 minutes is within 10")
	}
	if !rep.OverBudget(5 * time.Minute) {
		t.Fatal("a median of 8 minutes is over 5")
	}
}

func TestSummarizeEvenAndEmpty(t *testing.T) {
	rep := Summarize([]Run{{Duration: 2 * time.Minute}, {Duration: 4 * time.Minute}}, Budget)
	if rep.Median != 3*time.Minute || rep.P90 != 4*time.Minute {
		t.Fatalf("median %s, p90 %s", rep.Median, rep.P90)
	}
	if empty := Summarize(nil, Budget); empty.Median != 0 || empty.OverBudget(Budget) {
		t.Fatalf("empty: %+v", empty)
	}
}

func TestMarkdown(t *testing.T) {
	runs, err := Parse(strings.NewReader(runsJSON))
	if err != nil {
		t.Fatal(err)
	}
	md := Summarize(runs, Budget).Markdown(Budget, 2)
	for _, want := range []string{"median **8m0s**", "1 over budget", "| 2 | b | 20m0s |", "| 4 | d | 8m0s |"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "| 1 | a |") {
		t.Errorf("markdown lists more than the 2 slowest:\n%s", md)
	}
	if md := Summarize(nil, Budget).Markdown(Budget, 2); !strings.Contains(md, "No finished") {
		t.Errorf("empty report: %s", md)
	}
}
