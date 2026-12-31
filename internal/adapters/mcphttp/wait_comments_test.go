package mcphttp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The wait tool says that a comment came with the answer, in words of tools,
// and leaves it to the inbox.
func TestTheWaitToolTellsOfComments(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	out, isErr := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "x"},
		"new_thread": true, "questions": []map[string]any{{"text": "One?"}}})
	var post spec.ShowOutput
	if err := json.Unmarshal([]byte(out), &post); isErr || err != nil || len(post.QuestionIDs) != 1 {
		t.Fatalf("post: %s", out)
	}
	owner, _ := e.Owner(t)
	if _, err := e.Library.SendAnswers(context.Background(), owner, post.ThreadID, library.SendAnswersInput{SendID: "send-with-comment",
		Answers:  []library.QueuedAnswer{{QuestionID: post.QuestionIDs[0], Text: "yes"}},
		Comments: []library.QueuedComment{{PostID: post.PostID, Kind: librarydomain.ReplyNote, Text: "Shorter"}}}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{post.QuestionIDs[0], post.PostID} {
		if said, isErr := call(t, cs, "wait", map[string]any{"question_id": id}); isErr || !strings.Contains(said, `"next_step":"There is 1 comment: call inbox."`) {
			t.Errorf("%s: %s", id, said)
		}
	}
	var in spec.ResponsesOutput
	said, _ := call(t, cs, "inbox", map[string]any{})
	if err := json.Unmarshal([]byte(said), &in); err != nil || len(in.Items) != 1 || in.Items[0].Text != "Shorter" {
		t.Errorf("the comment stays unread until the inbox gives it: %s", said)
	}
}
