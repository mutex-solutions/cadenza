package storetest

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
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
	second := answer("r_5", "q_2", 11)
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
	for question, want := range map[string]library.WaitedAnswer{"q_1": {Reply: *fix, FirstSeq: 10, Made: true}, "q_2": {Reply: *second, FirstSeq: 11, Made: true}} {
		if got, err := r.WaitedAnswer(ctx, owner, question, t0.Add(-time.Hour)); err != nil || got.ID != want.ID || got.FirstSeq != want.FirstSeq || !got.Made {
			t.Fatalf("WaitedAnswer %s: %+v %v, want %+v", question, got, err, want)
		}
	}
	_, err := r.WaitedAnswer(ctx, owner, "q_3", t0)
	wantNotFound(t, err)
	_, err = r.WaitedAnswer(ctx, "o_2", "q_1", t0)
	wantNotFound(t, err)
	_, err = r.MarkDelivered(ctx, owner, sID, 10, t0)
	must(t, err)
	checkInboxQuestions(t, r, first.Seq)
}

// testWaitedAnswerMadeBy: the session an answer is for made the artifact only
// when it holds an agent's work, as MadeBy says; not one that may edit it, not
// the owner's canvas, not an artifact that is gone. It also says whether that
// session is live.
func testWaitedAnswerMadeBy(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	w.allow(t, s)
	canvas := library.NewThread(w.a, "Canvas", t0)
	canvas.Author = string(permissiondomain.AuthorOwner)
	must(t, s.Library().CreateThread(ctx, canvas))
	for i, c := range []struct {
		name, thread, session string
		made                  bool
	}{
		{"the maker", w.thread, w.a.SessionID, true},
		{"a session the owner lets edit", w.thread, w.ed.SessionID, false},
		{"the owner's canvas", canvas.ID, w.a.SessionID, false},
		{"an artifact that is gone", "t_gone", w.a.SessionID, false},
	} {
		question := fmt.Sprint("q_made_", i)
		must(t, s.Library().CreateReply(ctx, &library.Reply{ID: fmt.Sprint("r_made_", i), Owner: owner, ThreadID: c.thread, SessionID: c.session,
			Kind: librarydomain.ReplyAnswer, QuestionID: question, Seq: int64(100 + i), CreatedAt: t0}))
		got, err := s.Library().WaitedAnswer(ctx, owner, question, t0.Add(-time.Hour))
		must(t, err)
		byID, _, err := s.Library().MadeBy(ctx, owner, c.session, []string{c.thread}, t0.Add(-time.Hour))
		must(t, err)
		if !got.Live {
			t.Errorf("%s: a live session is said to have ended", c.name)
		}
		if got.Made != c.made || byID[c.thread] != c.made {
			t.Errorf("%s: made %v, MadeBy %v, want %v", c.name, got.Made, byID[c.thread], c.made)
		}
	}
	ended := func(how, question string, since time.Time) {
		t.Helper()
		if got, err := s.Library().WaitedAnswer(ctx, owner, question, since); err != nil || got.Live {
			t.Errorf("%s: %+v %v, want the answer of a session that ended", how, got, err)
		}
	}
	ended("not used since", "q_made_0", t0.Add(time.Hour))
	_, err := s.Access().RevokeAgentSession(ctx, owner, w.a.SessionID, t0)
	must(t, err)
	ended("revoked", "q_made_0", t0.Add(-time.Hour))
	must(t, s.Access().RemoveMachine(ctx, owner, w.ed.MachineID, t0))
	ended("its computer removed", "q_made_1", t0.Add(-time.Hour))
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
