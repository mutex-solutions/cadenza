package library_test

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A comment sent again with its id, because the answer to the first call got
// lost, is stored once and reaches the agent once.
func TestCommentSentTwiceArrivesOnce(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(1))
	for name, in := range map[string]library.ReplyInput{
		"a note":              {PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: "Too long", SendID: "comment-01"},
		"a comment on a part": {PostID: out.PostID, Kind: librarydomain.ReplyComment, Text: "Why?", Spot: &library.Spot{Block: "rules"}, SendID: "comment-02"},
	} {
		before := len(f.thread(t, out.ThreadID).Replies)
		first, err := f.Library.AddReply(ctx, f.owner, in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		again, err := f.Library.AddReply(ctx, f.owner, in)
		if err != nil {
			t.Fatalf("%s, again: %v", name, err)
		}
		if again.ReplyID != first.ReplyID || first.To == nil || again.To == nil || *again.To != *first.To {
			t.Fatalf("%s: the second press returned %+v, want the first reply %+v", name, again, first)
		}
		v := f.thread(t, out.ThreadID)
		if len(v.Replies) != before+1 || v.Replies[len(v.Replies)-1].SendID != in.SendID {
			t.Fatalf("%s: %d replies, want one more than %d, named by its send: %+v", name, len(v.Replies), before, v.Replies)
		}
	}
	resp, err := f.Library.Responses(ctx, f.a)
	if err != nil || len(resp.Items) != 2 {
		t.Fatalf("the agent got %d comments, want 2: %v", len(resp.Items), err)
	}
}

// Taken back, a comment doesn't return with a late second call.
func TestCommentRetryAfterTakeBack(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(1))
	in := library.ReplyInput{PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: "Too long", SendID: "comment-01"}
	first, err := f.Library.AddReply(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Library.TakeBack(ctx, f.owner, first.ReplyID); err != nil {
		t.Fatal(err)
	}
	if again, err := f.Library.AddReply(ctx, f.owner, in); err != nil || again.ReplyID != first.ReplyID || !again.TakenBack || first.TakenBack {
		t.Fatalf("the late call: %+v %v, want the first reply, said to be taken back", again, err)
	}
	if v := f.thread(t, out.ThreadID); len(v.Replies) != 0 {
		t.Fatalf("the late call stored it again: %+v", v.Replies)
	}
}

// Without an id, as older apps send it, the same words twice are two
// comments. An id can't carry other words, nor be a bad one.
func TestCommentSendIDs(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(1))
	note := library.ReplyInput{PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: "Again"}
	for range 2 {
		if _, err := f.Library.AddReply(ctx, f.owner, note); err != nil {
			t.Fatal(err)
		}
	}
	note.SendID = "comment-01"
	if _, err := f.Library.AddReply(ctx, f.owner, note); err != nil {
		t.Fatal(err)
	}
	other := note
	other.Text = "Something else"
	if _, err := f.Library.AddReply(ctx, f.owner, other); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an id used for other words: %v, want a conflict", err)
	}
	note.SendID = "short"
	if _, err := f.Library.AddReply(ctx, f.owner, note); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a bad id: %v, want it refused", err)
	}
	if v := f.thread(t, out.ThreadID); len(v.Replies) != 3 {
		t.Fatalf("%d replies, want 3", len(v.Replies))
	}
}

// Once the agent has picked a comment up, a late second call brings it nothing.
func TestCommentRetryAfterPickup(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(1))
	in := library.ReplyInput{PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: "Too long", SendID: "comment-01"}
	first, err := f.Library.AddReply(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := f.Library.Responses(ctx, f.a)
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Items; len(got) != 1 {
		t.Fatalf("picked up %d comments, want 1", len(got))
	}
	if err := f.Library.Acknowledge(ctx, f.a, library.AckInput{Cursor: resp.Cursor, ReplyIDs: []string{first.ReplyID}}); err != nil {
		t.Fatal(err)
	}
	if again, err := f.Library.AddReply(ctx, f.owner, in); err != nil || again.ReplyID != first.ReplyID || again.TakenBack {
		t.Fatalf("the late call: %+v %v, want the first reply", again, err)
	}
	if resp, err := f.Library.Responses(ctx, f.a); err != nil || len(resp.Items) != 0 {
		t.Fatalf("the agent got it again: %+v %v", resp.Items, err)
	}
}

// A sketch is the same one in whatever order its label's fields come, and
// another one when an order or a number that means something changed.
func TestSketchRetryIgnoresFieldOrder(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(1))
	in := library.ReplyInput{PostID: out.PostID, Kind: librarydomain.ReplySketch, Text: "Here", SendID: "comment-01",
		Extra: json.RawMessage(`{"labels":[{"x":1,"y":2},{"x":9007199254740993}]}`)}
	first, err := f.Library.AddReply(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	in.Extra = json.RawMessage(`{"labels": [{"y":2,"x":1}, {"x":9007199254740993}]}`)
	if again, err := f.Library.AddReply(ctx, f.owner, in); err != nil || again.ReplyID != first.ReplyID {
		t.Fatalf("other field order: %+v %v, want the first reply", again, err)
	}
	for _, other := range []string{`{"labels":[{"x":9007199254740993},{"x":1,"y":2}]}`, `{"labels":[{"x":1,"y":2},{"x":9007199254740992}]}`} {
		in.Extra = json.RawMessage(other)
		if _, err := f.Library.AddReply(ctx, f.owner, in); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("%s: %v, want a conflict", other, err)
		}
	}
}
