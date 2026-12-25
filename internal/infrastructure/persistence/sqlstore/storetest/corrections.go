package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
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
	checkCorrectionStays(t, r, th.ID, sID)
}

// checkCorrectionStays: when the thread changes hands, an answer nobody
// picked up moves, and a correction of one that was picked up does not.
func checkCorrectionStays(t *testing.T, r library.Store, threadID, sessionID string) {
	t.Helper()
	before, err := r.GetReply(ctx, owner, "r_1")
	must(t, err)
	must(t, r.MoveUndelivered(ctx, owner, threadID, sessionID, "s_next"))
	fix, err := r.GetReply(ctx, owner, "r_1")
	must(t, err)
	if fix.SessionID != before.SessionID || fix.Seq != before.Seq {
		t.Fatalf("the correction moved to %s with number %d", fix.SessionID, fix.Seq)
	}
	if other, err := r.GetReply(ctx, owner, "r_5"); err != nil || other.SessionID != "s_next" {
		t.Fatalf("an answer not picked up stayed: %+v %v", other, err)
	}
}

// testStatusChangesBetween: only the thread's own status changes between the
// two replies count, and none once the log no longer holds the earlier one.
func testStatusChangesBetween(t *testing.T, s Store) {
	r := s.Library()
	add := func(thread, kind, ref string, at time.Time) {
		must(t, r.AppendEvent(ctx, &eventlogdomain.Event{Owner: owner, Kind: kind, ThreadID: thread, RefID: ref, At: at}))
	}
	status := eventlogdomain.EventThreadStatus
	later := t0.Add(time.Hour)
	add("t_1", status, "t_1", t0)
	add("t_1", eventlogdomain.EventReplyAdded, "r_1", t0)
	add("t_2", status, "t_2", later)
	add("t_1", eventlogdomain.EventQuestionAsked, "q_1", later)
	add("t_1", status, "t_1", later)
	add("t_1", eventlogdomain.EventReplyAdded, "r_2", later)
	add("t_1", eventlogdomain.EventThreadReady, "t_1", later)
	add("t_1", status, "t_1", later)
	add("t_1", eventlogdomain.EventReplyAdded, "r_3", later)
	reply := func(id string) *library.Reply { return &library.Reply{ID: id, Owner: owner, ThreadID: "t_1"} }
	check := func(earlier, last string, want int) {
		t.Helper()
		if n, err := r.StatusChangesBetween(ctx, reply(earlier), reply(last)); err != nil || n != want {
			t.Fatalf("between %s and %s: %d %v, want %d", earlier, last, n, err, want)
		}
	}
	check("r_1", "r_2", 1)
	check("r_2", "r_3", 2)
	_, err := s.Events().DeleteEventsBefore(ctx, later)
	must(t, err)
	check("r_1", "r_2", 0)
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
