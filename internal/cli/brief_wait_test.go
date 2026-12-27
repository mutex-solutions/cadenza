package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Most of a long wait is asking again. --brief then costs a line, not the
// whole list, and never holds back an answer the agent doesn't have.
func TestABriefWaitGivesOnlyWhatIsNew(t *testing.T) {
	had := `{"question":"q_had","status":"answered","picked_up":true,"answer":{"id":"r_had","text":"yes"}}`
	fresh := `{"question":"q_new","status":"answered","answer":{"id":"r_new","text":"no"}}`
	rest := `{"question":"q_open","status":"open"},{"question":"q_gone","status":"withdrawn"},{"question":"q_no","status":"dismissed"}`
	run := func(state string, args ...string) (spec.PostAnswers, *fakeRun) {
		f := newFakeAPI(t)
		f.answer("GET /api/v1/version", spec.Version{Features: []string{spec.FeatureQuestions}})
		f.answer(ackCall, struct{}{})
		f.answer(postAnswersCall, json.RawMessage(state))
		r := f.run("", append([]string{"wait", "p_1", "--timeout", "1"}, args...)...)
		var out spec.PostAnswers
		if err := json.Unmarshal(r.out.Bytes(), &out); err != nil {
			t.Fatalf("exit %d: %s %s", r.code, r.out.String(), r.errOut.String())
		}
		return out, r
	}
	ids := func(out spec.PostAnswers) string {
		var all []string
		for _, it := range out.Items {
			all = append(all, it.QuestionID)
		}
		return strings.Join(all, " ")
	}
	open := `{"post":"p_1","thread":"t_1","status":"open","open":1,"items":[` + had + "," + fresh + "," + rest + `]}`
	out, r := run(open, "--brief")
	if r.code != spec.ExitStillOpen || out.Open != 1 || ids(out) != "q_new q_no" || out.Items[0].Answer == nil {
		t.Errorf("exit %d: %s", r.code, r.out.String())
	}
	if out, r = run(open); ids(out) != "q_had q_new q_open q_gone q_no" || strings.Contains(r.out.String(), "picked_up") {
		t.Errorf("without --brief: %s", r.out.String())
	}
	closed := `{"post":"p_1","thread":"t_1","status":"closed","open":0,"items":[` + had + "," + fresh + `]}`
	if out, r = run(closed, "--brief"); r.code != spec.ExitAnswered || ids(out) != "q_had q_new" {
		t.Errorf("the end gives every answer: exit %d, %s", r.code, r.out.String())
	}
	nothing := `{"post":"p_1","thread":"t_1","status":"open","open":1,"items":[{"question":"q_open","status":"open"}]}`
	if _, r = run(nothing, "--brief"); !strings.Contains(r.out.String(), `"items":[]`) {
		t.Errorf("nothing new: %s", r.out.String())
	}
}
