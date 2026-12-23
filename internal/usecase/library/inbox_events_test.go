package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An open page follows only events that name its artifact: reading the inbox
// tells each artifact whose replies it delivered, once.
func TestInboxAckNamesEachDeliveredArtifact(t *testing.T) {
	f := setup(t)
	threads := map[string]int{}
	for _, retry := range []string{"r1", "r2"} {
		show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: retry, Attachments: []library.AttachmentInput{f.uiChange(t)}})
		mustOK(t, err)
		for _, text := range []string{"one", "two"} {
			_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyNote, Text: text})
			mustOK(t, err)
		}
		threads[show.ThreadID] = 0
	}
	resp, err := f.Library.Responses(ctx, f.a)
	mustOK(t, err)
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	mustOK(t, f.Library.Ack(ctx, f.a, resp.Cursor))
	for range threads {
		ev := <-sub.C
		if _, ours := threads[ev.ThreadID]; ev.Kind != eventlogdomain.EventReplyDelivered || !ours {
			t.Fatalf("the delivery event must name the artifact: %+v", ev)
		}
		threads[ev.ThreadID]++
	}
	select {
	case ev := <-sub.C:
		t.Fatalf("one event per artifact is enough: %+v", ev)
	default:
	}
	for id, n := range threads {
		if n != 1 {
			t.Fatalf("artifact %s got %d delivery events, want 1", id, n)
		}
	}
}
