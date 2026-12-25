package nightly

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// MaxAttempts is how often a night is tried when no runner was free. Each
// attempt already waits about 15 minutes for one.
const MaxAttempts = 3

// Verdict is what to do about a finished run.
type Verdict string

// The verdicts.
const (
	Passed Verdict = "passed" // every job succeeded
	Retry  Verdict = "retry"  // nothing failed, but a job never got a runner
	Report Verdict = "report" // a job failed, or no runner was free in any attempt
)

// Job is the part of a GitHub workflow job this package reads.
type Job struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	RunnerID   int64  `json:"runner_id"`
}

// Parse reads the body of GET /repos/{owner}/{repo}/actions/runs/{id}/jobs.
// The job that asks is still running, so unfinished jobs are left out.
func Parse(r io.Reader) ([]Job, error) {
	var body struct {
		Jobs []Job `json:"jobs"`
	}
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return nil, fmt.Errorf("read the run's jobs: %w", err)
	}
	var out []Job
	for _, j := range body.Jobs {
		if j.Status == "completed" {
			out = append(out, j)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("read the run's jobs: no finished job")
	}
	return out, nil
}

// noRunner reports whether GitHub gave up on j before any runner took it.
func (j Job) noRunner() bool { return j.Conclusion == "cancelled" && j.RunnerID == 0 }

// Judge returns what to do about attempt (from 1) of a night, and a sentence
// per job that did not pass.
func Judge(jobs []Job, attempt int) (verdict Verdict, details []string) {
	verdict = Passed
	for _, j := range jobs {
		switch {
		case j.Conclusion == "success":
		case j.noRunner():
			details = append(details, fmt.Sprintf("%s: no runner was free (attempt %d of %d), so nothing ran.", j.Name, attempt, MaxAttempts))
			if verdict == Passed {
				verdict = Retry
			}
		default:
			details = append(details, fmt.Sprintf("%s: %s.", j.Name, strings.ReplaceAll(j.Conclusion, "_", " ")))
			verdict = Report
		}
	}
	if verdict == Retry && attempt >= MaxAttempts {
		verdict = Report
	}
	return verdict, details
}
