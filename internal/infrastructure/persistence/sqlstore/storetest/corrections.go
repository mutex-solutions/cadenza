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
	for _, id := range []string{"q_1", "q_2", "q_3"} {
		must(t, r.CreateQuestion(ctx, &library.Question{ID: id, Owner: owner, SessionID: sID, ThreadID: th.ID,
			RetryID: id, Text: "question " + id, CreatedAt: t0}))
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
	_, err := r.MarkDelivered(ctx, owner, sID, 10, t0)
	must(t, err)
	checkInboxQuestions(t, r, first.Seq)
}

func checkInboxQuestions(t *testing.T, r library.Store, firstSeq int64) {
	t.Helper()
	ids := []string{"q_1", "q_3", "q_1"}
	page, err := r.InboxQuestions(ctx, owner, ids)
	must(t, err)
	q := page["q_1"]
	if len(page) != 2 || q.Text != "question q_1" || q.FirstAnswerSeq == nil || *q.FirstAnswerSeq != firstSeq ||
		page["q_3"].Text != "question q_3" || page["q_3"].FirstAnswerSeq != nil {
		t.Fatalf("inbox page: %+v", page)
	}
	if other, err := r.InboxQuestions(ctx, "o_other", ids); err != nil || len(other) != 0 {
		t.Fatalf("another owner's questions: %+v %v", other, err)
	}
}
