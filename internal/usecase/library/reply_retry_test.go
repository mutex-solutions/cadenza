package library_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestAgentReplyRetryWritesNothing(t *testing.T) {
	f := setup(t)
	f.Handle(t, f.owner, "olga")
	id := f.post(t, "Plan")
	store := f.Store.Library()
	posts, err := store.ListPosts(ctx, f.owner, id)
	mustOK(t, err)
	note, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: posts[0].ID, Kind: librarydomain.ReplyNote, Text: "Checked?"})
	mustOK(t, err)
	send := func(text string) error { return f.Library.AgentReply(ctx, f.a, note.ReplyID, text) }
	check := func(text string, at time.Time, count int) {
		t.Helper()
		rep, err := store.GetReply(ctx, f.owner, note.ReplyID)
		mustOK(t, err)
		if rep.AgentReply != text || rep.AgentReplyAt == nil || !rep.AgentReplyAt.Equal(at) {
			t.Errorf("reply %q at %v, want %q at %v", rep.AgentReply, rep.AgentReplyAt, text, at)
		}
		mentions, err := store.MentionsWaiting(ctx, f.owner)
		mustOK(t, err)
		if mentions != count {
			t.Errorf("%d mentions, want %d", mentions, count)
		}
	}
	const first = "Yes, @mai"
	at := f.Clock.Now()
	before := f.lastEvent(t)
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() { <-start; results <- send(first) }()
	}
	close(start)
	for range 2 {
		mustOK(t, <-results)
	}
	f.Clock.Advance(time.Minute)
	mustOK(t, send(first))
	check(first, at, 1)
	if n := f.lastEvent(t) - before; n != 1 {
		t.Errorf("%d events for one reply", n)
	}
	wantDid(t, f.traced(t, id), "agent version post v1", "person commented reply v1", "agent replied reply")
	const changed = "Not yet, @bao"
	mustOK(t, send(changed))
	check(changed, f.Clock.Now(), 2)
	wantDid(t, f.traced(t, id), "agent version post v1", "person commented reply v1", "agent replied reply", "agent replied reply")
}
