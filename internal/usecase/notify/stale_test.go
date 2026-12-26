package notify_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestWaitingNotificationsMustStillBeCurrent(t *testing.T) {
	e, owner, a := setup(t)
	sub := e.Bus.Subscribe(100)
	defer sub.Close()
	q, err := e.Library.Ask(ctx, a, library.AskInput{Title: "Plan", Text: "Ready?", RetryID: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Library.Withdraw(ctx, a, library.WithdrawInput{IDs: []string{q.QuestionID}}); err != nil {
		t.Fatal(err)
	}
	_, asker := e.Session(t, e.Machine(t, "second"), "s2")
	access, err := e.Library.RequestAccess(ctx, asker, q.ThreadID, "read", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Permission.DecideRequest(ctx, owner, access.RequestID, permissiondomain.DecisionDenyMuteMachine); err != nil {
		t.Fatal(err)
	}
	publish := publishRequest(t, e, a, owner)
	if _, err := e.Sharing.DecidePublish(ctx, owner, publish, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny}); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for len(sub.C) > 0 {
		ev := <-sub.C
		switch ev.Kind {
		case eventlogdomain.EventQuestionAsked, eventlogdomain.EventAccessRequested, eventlogdomain.EventPublishRequested:
			checked++
			if err := e.Notify.Handle(ctx, ev); err != nil {
				t.Fatal(err)
			}
		}
	}
	if checked != 3 {
		t.Fatalf("checked %d events, want 3", checked)
	}
	if msgs := e.Push.Messages(); len(msgs) != 0 {
		t.Errorf("sent %d notifications for closed questions or requests", len(msgs))
	}
}

func TestOnlyTheLastHourOfNotificationsIsSent(t *testing.T) {
	e, owner, _ := setup(t)
	for i, age := range []time.Duration{time.Hour + time.Millisecond, time.Hour, time.Minute} {
		ev := eventlogdomain.Event{Seq: int64(i + 1), Owner: owner, At: e.Clock.Now().Add(-age), Kind: eventlogdomain.EventDeviceSignedIn}
		for range 2 {
			if err := e.Notify.Handle(ctx, ev); err != nil {
				t.Fatal(err)
			}
		}
	}
	if msgs := e.Push.Messages(); len(msgs) != 2 {
		t.Fatalf("sent %d notifications; want just the two no older than an hour, once each", len(msgs))
	}
}

func TestWaitingNotificationsSkipRemovedLinksAndOldReadyStates(t *testing.T) {
	e, owner, a := setup(t)
	show, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}})
	if err != nil {
		t.Fatal(err)
	}
	id := linkBy(t, e, a, show.ThreadID, false)
	if err := e.Store.Sharing().RemoveSent(ctx, owner, id, e.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	for i, kind := range []string{eventlogdomain.EventCopyPublished, eventlogdomain.EventThreadReady} {
		ev := eventlogdomain.Event{Seq: int64(2000 + i), Owner: owner, Kind: kind, ThreadID: show.ThreadID, RefID: id, At: e.Clock.Now()}
		if err := e.Notify.Handle(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if msgs := e.Push.Messages(); len(msgs) != 0 {
		t.Fatalf("sent %d obsolete link or ready notifications", len(msgs))
	}
}

func TestWaitingQuestionSetCountsOnlyOpenQuestions(t *testing.T) {
	e, _, a := setup(t)
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	out, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}, Questions: []library.PostQuestion{{Text: "A?"}, {Text: "B?"}, {Text: "C?"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Library.Withdraw(ctx, a, library.WithdrawInput{IDs: out.QuestionIDs[:1]}); err != nil {
		t.Fatal(err)
	}
	drain(t, e, sub)
	if msgs := e.Push.Messages(); len(msgs) != 1 || msgs[0].Title != "Claude Code asks 2 questions · vm-03" {
		t.Fatalf("expected two open questions: %+v", msgs)
	}
}
