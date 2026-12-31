package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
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

// A brief wait still says that comments came with an answer it gives, and
// doesn't say it again with nothing new.
func TestABriefWaitTellsOfComments(t *testing.T) {
	const told = "There is 1 comment: run `cadenza inbox`."
	for picked, want := range map[string]string{"": told, `"picked_up":true,`: ""} {
		f := newFakeAPI(t)
		f.answer("GET /api/v1/version", spec.Version{Features: []string{spec.FeatureQuestions}})
		f.answer(ackCall, struct{}{})
		f.answer(postAnswersCall, json.RawMessage(`{"post":"p_1","thread":"t_1","status":"open","open":1,"next_step":"`+told+`","items":[`+
			`{"question":"q_1","status":"answered",`+picked+`"answer":{"id":"r_1","text":"yes"}},{"question":"q_2","status":"open"}]}`))
		r := f.run("", "wait", "p_1", "--timeout", "1", "--brief")
		var out spec.PostAnswers
		if err := json.Unmarshal(r.out.Bytes(), &out); err != nil || r.code != spec.ExitStillOpen || out.NextStep != want {
			t.Errorf("%q: exit %d, %q, want %q: %v", picked, r.code, out.NextStep, want, err)
		}
	}
}

// The server says what there is, and its next answers come too late: the wait
// gives what it was told, not an empty list.
func TestAWaitKeepsWhatItReadBeforeTheDeadline(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Features: []string{spec.FeatureQuestions}})
	f.answer(ackCall, struct{}{})
	var asked atomic.Int32
	f.handle(postAnswersCall, func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(1) > 1 {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"post":"p_1","thread":"t_1","status":"open","open":1,"items":[` +
			`{"question":"q_1","status":"answered","answer":{"id":"r_1","text":"yes"}},{"question":"q_2","status":"open"}]}`))
	})
	r := f.run("", "wait", "p_1", "--timeout", "1")
	var out spec.PostAnswers
	if err := json.Unmarshal(r.out.Bytes(), &out); err != nil {
		t.Fatalf("exit %d: %s %s", r.code, r.out.String(), r.errOut.String())
	}
	if r.code != spec.ExitStillOpen || out.Open != 1 || len(out.Items) != 2 || f.called(ackCall) != 1 {
		t.Errorf("exit %d, picked up %d times: %s", r.code, f.called(ackCall), r.out.String())
	}
}
