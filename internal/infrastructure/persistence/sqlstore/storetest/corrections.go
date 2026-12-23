package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testCorrections: a question's second answer is the current one, and finds
// the one it corrected by the order they were sent, whatever their ids.
func testCorrections(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	answer := func(id, question string, seq int64) *library.Reply {
		rep := &library.Reply{ID: id, Owner: owner, ThreadID: th.ID, SessionID: sID, Kind: librarydomain.ReplyAnswer,
			QuestionID: question, Seq: seq, CreatedAt: t0}
		must(t, r.CreateReply(ctx, rep))
		return rep
	}
	first := answer("r_9", "q_1", 10)
	answer("r_5", "q_2", 11)
	fix := answer("r_1", "q_1", 12)
	if got, err := r.AnswerFor(ctx, owner, "q_1"); err != nil || got.ID != fix.ID {
		t.Fatalf("AnswerFor gives the latest: %+v %v", got, err)
	}
	if got, err := r.AnswerBefore(ctx, fix); err != nil || got.ID != first.ID {
		t.Fatalf("AnswerBefore a correction: %+v %v", got, err)
	}
	if got, err := r.AnswerBefore(ctx, first); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("AnswerBefore the first answer: %+v %v", got, err)
	}
}
