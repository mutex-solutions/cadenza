package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestHintsUseOnlyIdentifierWords(t *testing.T) {
	for _, id := range []string{"q_a; b", "p_`draft`", "pr_$(draft)", "r_'", "q_a\nb", "--help"} {
		var errOut bytes.Buffer
		a := App{Stderr: &errOut}
		a.warnResponseSave(id, errors.New("full"))
		for _, msg := range []string{
			waitNext(id),
			postNext(spec.ShowOutput{QuestionID: id, QuestionStatus: spec.QuestionAnswered}),
			postNext(spec.ShowOutput{QuestionID: "q_a", QuestionStatus: id}),
			questionsNext(spec.ShowOutput{QuestionIDs: []string{"q_a"}, PostID: id}),
			shareNext(spec.AgentShareOutput{Status: spec.ShareWaiting, RequestID: id}),
			replacedNext(id),
			filesSaid(&spec.Response{ID: id, Files: []spec.ResponseFile{{}}}, " "),
			errOut.String(),
		} {
			if strings.Contains(msg, id) {
				t.Errorf("unexpected identifier in %q", msg)
			}
		}
	}
}
