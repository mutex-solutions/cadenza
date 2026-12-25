package mcphttp_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// wantThreeItems: a choice, a changed proposal and a withdrawn question.
func wantThreeItems(t *testing.T, st spec.PostAnswers, out string) {
	t.Helper()
	if a, b, c := st.Items[0], st.Items[1], st.Items[2]; a.Answer == nil || a.Answer.Choice != "Yes" || a.Key != "a" ||
		b.Answer == nil || b.Answer.Decision != spec.DecisionChange || b.Answer.Text != "Call it Checkout" || c.Status != spec.QuestionWithdrawn || c.Answer != nil {
		t.Fatalf("items: %s", out)
	}
}

// A cloud agent sends questions with its post, takes one back, and one wait
// on the post gives every answer and marks them picked up.
func TestCloudAgentQuestionsWithAPost(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	out, isErr := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "Hello"},
		"questions": []map[string]any{
			{"key": "a", "text": "Ship it?", "choices": []string{"Yes", "No"}, "recommend": "Yes", "reason": "Tests pass", "at": "body"},
			{"key": "b", "text": "Rename?", "proposal": "Call it Pay"},
			{"key": "c", "text": "Anything else?"},
		}})
	var show spec.ShowOutput
	if err := json.Unmarshal([]byte(out), &show); isErr || err != nil || len(show.QuestionIDs) != 3 {
		t.Fatalf("post: %s", out)
	}
	if again, _ := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "Hello"},
		"questions": []map[string]any{{"key": "a", "text": "Other?"}}}); strings.Contains(again, show.PostID) {
		t.Fatal("a post with other questions returned the first")
	}
	if out, isErr = call(t, cs, "withdraw", map[string]any{"ids": []string{show.QuestionIDs[2]}}); isErr || !strings.Contains(out, show.QuestionIDs[2]) {
		t.Fatalf("withdraw: %s", out)
	}
	var st spec.PostAnswers
	owner, _ := e.Owner(t)
	if _, err := e.Library.SendAnswers(context.Background(), owner, show.ThreadID, library.SendAnswersInput{SendID: "send-0001", Answers: []library.QueuedAnswer{
		{QuestionID: show.QuestionIDs[0], Choice: "Yes"}, {QuestionID: show.QuestionIDs[1], Decision: spec.DecisionChange, Text: "Call it Checkout"}}}); err != nil {
		t.Fatal(err)
	}
	// Nothing waits any more, so the full wait returns at once.
	out, _ = call(t, cs, "wait", map[string]any{"question_id": show.PostID})
	if err := json.Unmarshal([]byte(out), &st); err != nil || st.Status != spec.AnswersClosed || len(st.Items) != 3 {
		t.Fatalf("wait after answers: %s", out)
	}
	wantThreeItems(t, st, out)
	if inbox, _ := call(t, cs, "inbox", map[string]any{}); strings.Contains(inbox, "Call it Checkout") {
		t.Fatalf("the inbox repeats what wait gave: %s", inbox)
	}
	v, err := e.Library.ThreadView(context.Background(), owner, show.ThreadID)
	if picked := slices.IndexFunc(v.Replies, func(r library.ReplyView) bool { return !r.Delivered }); err != nil || len(v.Replies) != 2 || picked >= 0 {
		t.Fatalf("the answers show as not picked up: %+v %v", v.Replies, err)
	}
}

// What open gives of earlier answers says no and skipped, not just nothing.
func TestOpenTellsWhatWasDecidedOverMCP(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	out, isErr := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "Hello"},
		"questions": []map[string]any{{"text": "Rename?", "proposal": "Call it Pay"}, {"text": "Which colour?"}}})
	var show spec.ShowOutput
	if err := json.Unmarshal([]byte(out), &show); isErr || err != nil {
		t.Fatalf("post: %s", out)
	}
	owner, _ := e.Owner(t)
	for i, in := range []library.AnswerInput{{Decision: spec.DecisionReject, Note: "Too short"}, {Skip: true}} {
		if _, err := e.Library.Answer(context.Background(), owner, show.QuestionIDs[i], in); err != nil {
			t.Fatal(err)
		}
	}
	call(t, cs, "wait", map[string]any{"question_id": show.PostID})
	out, isErr = call(t, cs, "open", map[string]any{"artifact": show.ThreadID})
	wantOut(t, "open after the answers", out, isErr, false, `"decision":"reject"`, `"note":"Too short"`, `"skipped":true`)
}
