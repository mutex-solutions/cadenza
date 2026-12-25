package nightly

import (
	"reflect"
	"strings"
	"testing"
)

// starved is what the GitHub API returned for a night without a free macOS runner.
const starved = `{"jobs": [
 {"name": "Go", "status": "completed", "conclusion": "cancelled", "runner_id": 0, "runner_name": "", "steps": []},
 {"name": "iOS", "status": "completed", "conclusion": "cancelled", "runner_id": 0, "runner_name": "", "steps": []},
 {"name": "Report", "status": "in_progress", "conclusion": null, "runner_id": 7}
]}`

func TestParseLeavesOutTheAskingJob(t *testing.T) {
	jobs, err := Parse(strings.NewReader(starved))
	if err != nil {
		t.Fatal(err)
	}
	want := []Job{{Name: "Go", Status: "completed", Conclusion: "cancelled"}, {Name: "iOS", Status: "completed", Conclusion: "cancelled"}}
	if !reflect.DeepEqual(jobs, want) {
		t.Fatalf("jobs = %+v, want %+v", jobs, want)
	}
}

func TestParseRefusesWhatSaysNothing(t *testing.T) {
	for _, body := range []string{`{`, `{"jobs": []}`, `{"message": "Not Found"}`, `{"jobs": [{"name": "Report", "status": "in_progress"}]}`} {
		if jobs, err := Parse(strings.NewReader(body)); err == nil {
			t.Errorf("Parse(%s) = %+v, want an error: a passed night must be proven", body, jobs)
		}
	}
}

func TestJudge(t *testing.T) {
	ok := Job{Name: "Go", Conclusion: "success", RunnerID: 1}
	noRunner := Job{Name: "iOS", Conclusion: "cancelled"}
	failed := Job{Name: "iOS", Conclusion: "failure", RunnerID: 2}
	timedOut := Job{Name: "Go", Conclusion: "timed_out", RunnerID: 3}
	stopped := Job{Name: "Go", Conclusion: "cancelled", RunnerID: 4}
	for _, tc := range []struct {
		name    string
		jobs    []Job
		attempt int
		want    Verdict
		details []string
	}{
		{"all passed", []Job{ok, ok}, 1, Passed, nil},
		{"no runner is tried again", []Job{ok, noRunner}, 1, Retry, []string{"iOS: no runner was free (attempt 1 of 3), so nothing ran."}},
		{"the last attempt is reported", []Job{ok, noRunner}, MaxAttempts, Report, []string{"iOS: no runner was free (attempt 3 of 3), so nothing ran."}},
		{"a failure is reported at once", []Job{ok, failed}, 1, Report, []string{"iOS: failure."}},
		{"a failure counts more than a missing runner", []Job{timedOut, noRunner}, 1, Report,
			[]string{"Go: timed out.", "iOS: no runner was free (attempt 1 of 3), so nothing ran."}},
		{"a job stopped while it ran is reported", []Job{stopped}, 1, Report, []string{"Go: cancelled."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, details := Judge(tc.jobs, tc.attempt)
			if got != tc.want || !reflect.DeepEqual(details, tc.details) {
				t.Errorf("got %s %q, want %s %q", got, details, tc.want, tc.details)
			}
		})
	}
}
