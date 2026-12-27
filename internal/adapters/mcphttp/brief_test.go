package mcphttp_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestABriefWaitOverMCPGivesEachAnswerOnce(t *testing.T) {
	e, srv, key := setup(t)
	owner, _ := e.Owner(t)
	cs := connect(t, srv.URL, key)
	var questions []map[string]any
	for i := range 100 {
		questions = append(questions, map[string]any{"text": fmt.Sprintf("Which colour %d?", i), "choices": []string{"Blue", "Green"}, "key": fmt.Sprintf("q%d", i)})
	}
	out, isErr := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "x"}, "questions": questions})
	var post spec.ShowOutput
	if isErr || json.Unmarshal([]byte(out), &post) != nil {
		t.Fatal(out)
	}
	wait := func(brief bool) (string, spec.PostAnswers) {
		out, isErr := call(t, cs, "wait", map[string]any{"question_id": post.PostID, "seconds": 1, "brief": brief})
		var st spec.PostAnswers
		if isErr || json.Unmarshal([]byte(out), &st) != nil {
			t.Fatal(out)
		}
		return out, st
	}
	check := func(when string, brief bool, open, items int) (string, spec.PostAnswers) {
		t.Helper()
		out, st := wait(brief)
		if st.Open != open || len(st.Items) != items {
			t.Fatalf("%s: %d open, %d items: %.300s", when, st.Open, len(st.Items), out)
		}
		return out, st
	}
	if out, _ := check("nothing answered", true, 100, 0); len(out) > 300 {
		t.Errorf("nothing answered takes %d bytes: %.300s", len(out), out)
	}
	if _, err := e.Library.Answer(t.Context(), owner, post.QuestionIDs[3], library.AnswerInput{Choice: "Green"}); err != nil {
		t.Fatal(err)
	}
	if out, st := check("one new answer", true, 99, 1); st.Items[0].Answer == nil || st.Items[0].Answer.Choice != "Green" {
		t.Errorf("one new answer: %.300s", out)
	}
	check("an answer it has", true, 99, 0)
	if out, st := check("the whole state", false, 99, 100); st.Items[3].Answer == nil || strings.Contains(out, "picked_up") {
		t.Errorf("the whole state: %.300s", out)
	}
}
