package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
