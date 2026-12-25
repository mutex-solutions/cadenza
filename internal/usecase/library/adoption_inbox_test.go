package library_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// What waits for a session stays its own: a new session of the same agent
// on the same computer, also one the owner then lets edit, never gets it.
func TestANewSessionGetsNothingThatWaited(t *testing.T) {
	f := setupTogether(t)
	sent, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: f.firstPost(t), Kind: librarydomain.ReplyNote, Text: "read me"})
	mustOK(t, err)
	_, next := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(24 * time.Hour)
	f.allowEdit(t, next)
	_, err = f.post(next, "two", 1)
	mustOK(t, err)
	if got := f.pickUp(t, next); len(got) != 0 {
		t.Fatalf("the new session picked up %v", got)
	}
	if v := f.thread(t, f.art); len(v.Replies) != 1 || v.Replies[0].Delivered || v.Replies[0].To == nil || v.Replies[0].To.SessionID != f.a.SessionID {
		t.Fatalf("the waiting note: %+v", v.Replies)
	}
	if got := f.pickUp(t, f.a); len(got) != 1 || got[0] != sent.ReplyID {
		t.Fatalf("the session it was for picked up %v", got)
	}
}
