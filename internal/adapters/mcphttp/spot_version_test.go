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

// The inbox and wait tools say which version of the artifact a line is of.
func TestTheToolsSayWhichVersionALineIsOf(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	out, isErr := call(t, cs, "post", map[string]any{"title": "Fix", "template": "code-change", "new_thread": true, "review": true,
		"data": map[string]any{"summary": "x", "diff": map[string]any{"diff": "--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-a\n+b\n"}}})
	var post spec.ShowOutput
	if err := json.Unmarshal([]byte(out), &post); isErr || err != nil {
		t.Fatalf("post: %s", out)
	}
	owner, _ := e.Owner(t)
	spot := &library.Spot{Block: "diff", Line: 1, Side: "new", Quote: "b"}
	if _, err := e.Library.AddReply(context.Background(), owner, library.ReplyInput{PostID: post.PostID, Kind: librarydomain.ReplyComment, Text: "Why?", Spot: spot}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Library.Answer(context.Background(), owner, post.QuestionID, library.AnswerInput{Verdict: spec.VerdictRequestChanges, Text: "No", PostID: post.PostID, Spot: spot}); err != nil {
		t.Fatal(err)
	}
	for tool, args := range map[string]map[string]any{"inbox": {}, "wait": {"question_id": post.QuestionID}} {
		said, isErr := call(t, cs, tool, args)
		if _, at, _ := strings.Cut(said, `"spot":{`); isErr || !strings.Contains(at, `"line":1`) || !strings.Contains(at, `"version":1`) {
			t.Errorf("%s names no version: %s", tool, said)
		}
	}
}
