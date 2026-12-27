package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func notifyAfterAnswer(t *testing.T, s Store, thread string) {
	t.Helper()
	for _, who := range []kernel.OwnerID{owner, "other"} {
		answered, err := s.Notify().AnsweredSincePost(ctx, who, thread, 13)
		must(t, err)
		if answered != (who == owner) {
			t.Fatalf("answer before post for %s: %v", who, answered)
		}
	}
}

func notifyOpenQuestion(t *testing.T, s Store, thread, closed, open string) {
	t.Helper()
	for _, id := range []string{closed, open} {
		must(t, s.Notify().CreateNotification(ctx, &notifydomain.Entry{ID: "n_" + id, Owner: owner, ThreadID: thread, QuestionID: id, Kind: notifydomain.KindQuestion, Status: notifydomain.StatusHeld, CreatedAt: t0}))
	}
	_, err := s.Notify().ClaimHeld(ctx, owner)
	must(t, err)
	dropped, err := s.Notify().DropClosedClaimed(ctx, owner)
	must(t, err)
	rows, err := s.Notify().ListNotifications(ctx, owner, 10)
	must(t, err)
	if dropped != 1 || len(rows) != 1 || rows[0].QuestionID != open || rows[0].DeviceID != "" {
		t.Fatalf("claimed questions: %d dropped, kept %+v", dropped, rows)
	}
}

// notifyArchivedQuestion: a question of archived work is not in the summary,
// as Needs you doesn't count it. Other news of that work is.
func notifyArchivedQuestion(t *testing.T, s Store, thread *library.Thread, open string) {
	t.Helper()
	n := s.Notify()
	to := func(status string) {
		t.Helper()
		must(t, thread.SetStatus(status, t0))
		must(t, s.Library().UpdateThread(ctx, thread))
	}
	must(t, n.UnclaimHeld(ctx, owner)) // the open question notifyOpenQuestion kept
	must(t, n.CreateNotification(ctx, &notifydomain.Entry{ID: "n_news", Owner: owner, ThreadID: thread.ID, Status: notifydomain.StatusHeld, CreatedAt: t0}))
	for _, c := range []struct {
		status  string
		dropped int
	}{{librarydomain.ThreadActive, 0}, {librarydomain.ThreadArchived, 1}} {
		to(c.status)
		_, err := n.ClaimHeld(ctx, owner)
		must(t, err)
		if dropped, err := n.DropClosedClaimed(ctx, owner); err != nil || dropped != c.dropped {
			t.Errorf("%s work: %d left out of the summary, want %d: %v", c.status, dropped, c.dropped, err)
		}
		must(t, n.UnclaimHeld(ctx, owner))
	}
	rows, err := n.ListNotifications(ctx, owner, 10)
	must(t, err)
	if len(rows) != 1 || rows[0].ID != "n_news" {
		t.Errorf("kept %+v, want only the news, not question %s", rows, open)
	}
	to(librarydomain.ThreadActive)
}
