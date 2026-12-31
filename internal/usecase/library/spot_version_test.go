package library_test

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// versionSaid is the version a spot names, as an agent reads it.
func versionSaid(t *testing.T, s *library.Spot) int {
	t.Helper()
	raw, _ := json.Marshal(s)
	var said struct{ Version int }
	if err := json.Unmarshal(raw, &said); err != nil {
		t.Fatal(err)
	}
	return said.Version
}

// A line, a part and a place on a picture are those of the version the comment
// was made on, so the inbox says which one that is: also when it is the
// newest, and none for a question that stands by itself.
func TestTheInboxSaysWhichVersionASpotIsOn(t *testing.T) {
	f := setup(t)
	post := func(thread, retry, template, data string) library.ShowOutput {
		t.Helper()
		out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Fix", ThreadID: thread, NewThread: thread == "", RetryID: retry,
			Attachments: []library.AttachmentInput{{Template: template, Data: json.RawMessage(data)}}})
		mustOK(t, err)
		return out
	}
	comment := func(post string, spot library.Spot) {
		t.Helper()
		_, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: post, Kind: librarydomain.ReplyComment, Text: "Why?", Spot: &spot})
		mustOK(t, err)
	}
	one := post("", "r1", "code-change", `{"summary":"x","diff":{"diff":"--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-a\n+b\n"}}`)
	two := post(one.ThreadID, "r2", "code-change", `{"summary":"x","diff":{"diff":"--- a/a.go\n+++ b/a.go\n@@ -1 +1,2 @@\n-a\n+new\n+b\n"}}`)
	question := post(one.ThreadID, "r3", library.DecisionTemplate, `{"what":"OK?","why":"check","if_yes":"go","if_no":"stop"}`)
	comment(one.PostID, library.Spot{Block: "diff", Line: 1, Side: "new", Quote: "b"})
	comment(one.PostID, library.Spot{Block: "summary"})
	comment(one.PostID, library.Spot{Block: "diff", X: 0.1, Y: 0.2, W: 0.3, H: 0.4})
	comment(two.PostID, library.Spot{Block: "diff", Line: 2, Side: "new", Quote: "b"})
	comment(question.PostID, library.Spot{Block: "what"})

	inbox, err := f.Library.Responses(ctx, f.a)
	mustOK(t, err)
	got := make([]int, len(inbox.Items))
	for i, it := range inbox.Items {
		got[i] = versionSaid(t, it.Spot)
	}
	eq(t, "the versions the inbox names", got, []int{1, 1, 1, 2, 0})
}
