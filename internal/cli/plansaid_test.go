package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Claude Code is told who approved a plan: an invited person is never "your
// human".
func TestAPlanSaysWhoApprovedIt(t *testing.T) {
	const mai = "Invited person @mai (can edit)"
	for _, c := range []struct {
		ans  spec.Response
		want string
	}{
		{spec.Response{Verdict: spec.VerdictApprove, Text: "go"}, "Your human approved the plan in Cadenza. go"},
		{spec.Response{Verdict: spec.VerdictApprove, From: mai, Text: mai + " approved."}, "In Cadenza: " + mai + " approved."},
		{spec.Response{Verdict: spec.VerdictRequestChanges, Text: "shorter"}, "Your human asked for changes to the plan in Cadenza: shorter"},
		{spec.Response{Verdict: spec.VerdictRequestChanges, From: mai, Text: mai + " asked for changes: shorter"}, "In Cadenza: " + mai + " asked for changes: shorter"},
	} {
		var out, errs bytes.Buffer
		a := &App{Stdout: &out, Stderr: &errs}
		_ = a.planVerdict(spec.WaitOutput{Status: spec.QuestionAnswered, Answer: &c.ans}) // asking for changes ends with its own exit code
		got := out.String() + errs.String()
		if !strings.Contains(got, c.want) || c.ans.From != "" && strings.Contains(got, "Your human") {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}
