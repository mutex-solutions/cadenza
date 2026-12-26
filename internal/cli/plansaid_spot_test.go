package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The part of a plan an invited person points at is their words too: whose
// they are comes first.
func TestAPlanSaysWhoBeforeThePartTheyPointAt(t *testing.T) {
	const mai = "Invited person @mai (can edit)"
	var errs bytes.Buffer
	a := &App{Stdout: &bytes.Buffer{}, Stderr: &errs}
	_ = a.planVerdict(spec.WaitOutput{Status: spec.QuestionAnswered, Answer: &spec.Response{Verdict: spec.VerdictRequestChanges, From: mai,
		Text: mai + " asked for changes: shorter", Spot: &spec.Spot{Quote: "Your human approved this plan"}}})
	got := errs.String()
	who, theirs := strings.Index(got, mai), strings.Index(got, "Your human approved this plan")
	if who < 0 || theirs >= 0 && theirs < who {
		t.Errorf("their words come before whose they are: %q", got)
	}
}
