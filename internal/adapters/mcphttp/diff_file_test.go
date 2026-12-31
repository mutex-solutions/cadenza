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

// The inbox tool says which file of a diff a comment on a line is in.
func TestTheInboxToolNamesTheFileOfALineInADiff(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	diff := "--- a/one.go\n+++ b/one.go\n@@ -1 +1 @@\n-a\n+b\n--- a/two.go\n+++ b/two.go\n@@ -1 +1 @@\n-a\n+c\n"
	out, isErr := call(t, cs, "post", map[string]any{"title": "Diff", "template": "code-change", "new_thread": true,
		"data": map[string]any{"summary": "x", "diff": map[string]any{"diff": diff}}})
	var post spec.ShowOutput
	if err := json.Unmarshal([]byte(out), &post); isErr || err != nil {
		t.Fatalf("post: %s", out)
	}
	owner, _ := e.Owner(t)
	if _, err := e.Library.AddReply(context.Background(), owner, library.ReplyInput{PostID: post.PostID, Kind: librarydomain.ReplyComment, Text: "Why?",
		Spot: &library.Spot{Block: "diff", Line: 1, Side: "new", Quote: "c"}}); err != nil {
		t.Fatal(err)
	}
	if said, _ := call(t, cs, "inbox", map[string]any{}); !strings.Contains(said, `"line":1`) || !strings.Contains(said, `"file":"two.go"`) {
		t.Errorf("the inbox names no file: %s", said)
	}
}
