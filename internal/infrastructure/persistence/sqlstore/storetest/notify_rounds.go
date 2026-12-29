package storetest

import (
	"slices"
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

// logHolds: who's log is exactly the notifications ids, in any order.
func logHolds(t *testing.T, s Store, who kernel.OwnerID, ids ...string) {
	t.Helper()
	log, err := s.Notify().ListNotifications(ctx, who, 10)
	must(t, err)
	got := make([]string, 0, len(log))
	for _, e := range log {
		got = append(got, e.ID)
	}
	slices.Sort(got)
	if !slices.Equal(got, ids) {
		t.Fatalf("the log: %v, want %v", got, ids)
	}
}

// notifySettled: a held notification keeps what it is about, out of the log's
// ids, through a claim that is undone, and one of them is dropped alone.
func notifySettled(t *testing.T, s Store) {
	t.Helper()
	n := s.Notify()
	const who kernel.OwnerID = "o_settled"
	about := notifydomain.About{Kind: "sharing.changed", SessionID: "s_1", RefID: "mention:o_2"}
	for _, e := range []notifydomain.Entry{{ID: "n_about", About: about, ThreadID: "t_9"}, {ID: "n_kept", About: about}, {ID: "n_plain"}} {
		e.Owner, e.Status, e.CreatedAt = who, notifydomain.StatusHeld, t0
		must(t, n.CreateNotification(ctx, &e))
	}
	claimed := func() []notifydomain.Entry {
		t.Helper()
		_, err := n.ClaimHeld(ctx, who)
		must(t, err)
		rows, err := n.ClaimedAbout(ctx, who)
		must(t, err)
		return rows
	}
	if rows, err := n.ClaimedAbout(ctx, who); err != nil || len(rows) != 0 {
		t.Fatalf("before a claim: %+v %v", rows, err)
	}
	claimed()
	must(t, n.UnclaimHeld(ctx, who))
	rows := claimed()
	if len(rows) != 2 || rows[0].About != about || rows[0].ThreadID != "t_9" || rows[1].About != about {
		t.Fatalf("claimed: %+v", rows)
	}
	if gone, err := n.DropClaimed(ctx, "other", rows[0].ID); err != nil || gone {
		t.Fatalf("another account drops it: %v %v", gone, err)
	}
	if gone, err := n.DropClaimed(ctx, who, rows[0].ID); err != nil || !gone {
		t.Fatalf("drop: %v %v", gone, err)
	}
	logHolds(t, s, who, "n_kept", "n_plain")
	must(t, n.UnclaimHeld(ctx, who))
	if gone, err := n.DropClaimed(ctx, who, rows[1].ID); err != nil || gone {
		t.Fatalf("dropped though it isn't claimed: %v %v", gone, err)
	}
}
