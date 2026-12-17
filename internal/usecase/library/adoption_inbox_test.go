package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Adoption gives an undelivered reply a fresh delivery sequence above the
// destination session's acknowledged cursor, so its inbox returns it and an
// acknowledgement marks it delivered rather than skipping it as unseen.
func TestAdoptionRenumbersUndeliveredRepliesPastCursor(t *testing.T) {
	f := setup(t)
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyNote, Text: "read me"})
	mustOK(t, err)
	replies, err := f.Store.Library().ListReplies(ctx, f.owner, show.ThreadID)
	mustOK(t, err)
	if len(replies) != 1 {
		t.Fatalf("replies %+v", replies)
	}
	latest, err := f.Store.Events().LatestSeq(ctx, f.owner)
	mustOK(t, err)
	_, next := f.Session(t, f.mk, "session-2")
	mustOK(t, f.Store.Library().SetCursor(ctx, next.SessionID, max(latest, replies[0].Seq)))
	f.Clock.Advance(library.AdoptAfterIdle)
	_, err = f.Library.Show(ctx, next, library.ShowInput{Title: "round 2", ThreadID: show.ThreadID, RetryID: "r2",
		Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	resp, err := f.Library.Responses(ctx, next)
	mustOK(t, err)
	if len(resp.Items) != 1 || resp.Items[0].Text != "read me" || resp.Cursor <= latest {
		t.Fatalf("adopted inbox %+v; cursor %d, destination was at %d", resp.Items, resp.Cursor, latest)
	}
	mustOK(t, f.Library.Ack(ctx, next, resp.Cursor))
	checkReplyDelivered(t, f, show.ThreadID)
	again, err := f.Library.Responses(ctx, next)
	if err != nil || len(again.Items) != 0 {
		t.Fatalf("adopted reply repeated after ack: %+v %v", again, err)
	}
}

func checkReplyDelivered(t *testing.T, f *fixture, thread string) {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, thread)
	mustOK(t, err)
	if len(v.Replies) != 1 || !v.Replies[0].Delivered {
		t.Fatalf("acknowledging the adopted reply did not mark it delivered: %+v", v.Replies)
	}
}
