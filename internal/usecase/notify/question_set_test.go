package notify_test

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A post with sixty questions notifies once, and says how many they are.
func TestQuestionsSentWithAPostNotifyOnce(t *testing.T) {
	e, _, a := setup(t)
	sub := e.Bus.Subscribe(200)
	defer sub.Close()
	qs := make([]library.PostQuestion, 60)
	for i := range qs {
		qs[i] = library.PostQuestion{Text: fmt.Sprintf("Decision %d?", i+1)}
	}
	if _, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}, Questions: qs}); err != nil {
		t.Fatal(err)
	}
	drain(t, e, sub)
	msgs := e.Push.Messages()
	if len(msgs) != 1 {
		t.Fatalf("%d notifications for one post with questions, want 1: %+v", len(msgs), msgs)
	}
	if m := msgs[0]; m.Kind != notifydomain.KindQuestion || m.Title != "Claude Code asks 60 questions · vm-03" || m.Badge != 1 {
		t.Fatalf("the notification: %+v", m)
	}
}

// With a review as well, the review's notification is the only one.
func TestQuestionsWithAReviewNotifyOnce(t *testing.T) {
	e, _, a := setup(t)
	sub := e.Bus.Subscribe(50)
	defer sub.Close()
	if _, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1", Review: true, Attachments: []library.AttachmentInput{file(t, e, a)},
		Questions: []library.PostQuestion{{Text: "One?"}, {Text: "Two?"}}}); err != nil {
		t.Fatal(err)
	}
	drain(t, e, sub)
	if msgs := e.Push.Messages(); len(msgs) != 1 || msgs[0].Kind != notifydomain.KindReview {
		t.Fatalf("notifications: %+v", msgs)
	}
}
