package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Every write by id is scoped to the row's owner: a thread, question or
// reply carrying another owner's id is "not found" and changes nothing.
func testOwnerScopedWrites(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "mine", t0)
	must(t, r.CreateThread(ctx, th))
	q := &library.Question{ID: "q_scope", Owner: owner, ThreadID: th.ID, SessionID: sID, Text: "keep?",
		Status: librarydomain.QuestionOpen, RetryID: "rs", CreatedAt: t0}
	must(t, r.CreateQuestion(ctx, q))
	rep := &library.Reply{ID: "r_scope", Owner: owner, ThreadID: th.ID, SessionID: sID, Kind: librarydomain.ReplyNote, Seq: 1, CreatedAt: t0}
	must(t, r.CreateReply(ctx, rep))

	const thief = kernel.OwnerID("o_thief")
	forged := *th
	forged.Owner, forged.Title = thief, "taken"
	wantNotFound(t, r.UpdateThread(ctx, &forged))
	fq := *q
	fq.Owner, fq.Status = thief, librarydomain.QuestionDismissed
	wantNotFound(t, r.UpdateQuestion(ctx, &fq))
	fr := *rep
	at := t0.Add(time.Hour)
	fr.Owner, fr.DeliveredAt = thief, &at
	wantNotFound(t, r.UpdateReply(ctx, &fr))

	if got, _ := r.GetThread(ctx, owner, th.ID); got.Title != "mine" {
		t.Fatalf("another owner renamed the thread: %q", got.Title)
	}
	if got, _ := r.GetQuestion(ctx, owner, q.ID); got.Status != librarydomain.QuestionOpen {
		t.Fatalf("another owner closed the question: %s", got.Status)
	}
	if got, _ := r.GetReply(ctx, owner, rep.ID); got.DeliveredAt != nil {
		t.Fatal("another owner marked the reply delivered")
	}
}
