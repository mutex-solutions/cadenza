package library_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An agent takes back its own open questions, one by one or all of a post;
// they stay in the version's history and no longer wait for the owner.
func TestWithdrawOwnQuestions(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(4))
	q := out.QuestionIDs
	if _, err := f.Library.Answer(ctx, f.owner, q[3], library.AnswerInput{Text: "Done"}); err != nil {
		t.Fatal(err)
	}
	sub := f.Bus.Subscribe(20)
	defer sub.Close()
	got, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{q[0], q[0]}})
	if err != nil || !reflect.DeepEqual(got.Withdrawn, []string{q[0]}) || len(got.Already) != 0 {
		t.Fatalf("withdraw one: %+v %v", got, err)
	}
	if e := <-sub.C; e.Kind != eventlogdomain.EventQuestionChanged || e.RefID != q[0] {
		t.Fatalf("event %+v", e)
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, q[0])
	if err != nil || st.Status != librarydomain.QuestionWithdrawn || st.Answer != nil {
		t.Fatalf("the withdrawn question reads %+v %v", st, err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, q[0], library.AnswerInput{Choice: "A"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answering a withdrawn question: %v", err)
	}
	withdrawTheRest(t, f, out)
}

// withdrawTheRest: the post id takes the rest that is open; the answered one
// stays answered.
func withdrawTheRest(t *testing.T, f *fixture, out library.ShowOutput) {
	t.Helper()
	q := out.QuestionIDs
	got, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{out.PostID}})
	if err != nil || !reflect.DeepEqual(got.Withdrawn, []string{q[1], q[2]}) || !reflect.DeepEqual(got.Already, []string{q[0]}) {
		t.Fatalf("withdraw the post: %+v %v", got, err)
	}
	v := f.thread(t, out.ThreadID)
	if v.Thread.Open != 0 || len(v.Questions) != 4 || v.Questions[1].Status != librarydomain.QuestionWithdrawn ||
		v.Questions[1].ClosedAt == 0 || v.Questions[3].Status != librarydomain.QuestionAnswered {
		t.Fatalf("the owner sees %d open: %+v", v.Thread.Open, v.Questions)
	}
	if got := f.inbox(t); len(got) != 1 || got[q[3]].Text != "Done" {
		t.Fatalf("withdrawing must not read as an answer: %+v", got)
	}
}

// Naming a question that is already answered withdraws nothing at all, and
// only the session that asked may withdraw.
func TestWithdrawRefusals(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(3))
	q := out.QuestionIDs
	if _, err := f.Library.Answer(ctx, f.owner, q[1], library.AnswerInput{Text: "Done"}); err != nil {
		t.Fatal(err)
	}
	_, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{q[0], q[1]}})
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "already answered; nothing was withdrawn") {
		t.Fatalf("withdrawing an answered question: %v", err)
	}
	if v := f.thread(t, out.ThreadID); v.Thread.Open != 2 || v.Questions[0].Status != librarydomain.QuestionOpen {
		t.Fatalf("a refused withdraw changed something: %+v", v.Questions)
	}
	_, other := f.Session(t, f.mk, "session-2")
	for _, id := range []string{q[0], out.PostID, "q_missing", "p_missing"} {
		if _, err := f.Library.Withdraw(ctx, other, library.WithdrawInput{IDs: []string{id}}); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("another session withdrawing %s: %v", id, err)
		}
	}
	if _, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{}); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("no ids: %v", err)
	}
	if v := f.thread(t, out.ThreadID); v.Thread.Open != 2 {
		t.Fatalf("%d open after refusals, want 2", v.Thread.Open)
	}
}

// The owner's answer and the agent's withdrawal close the same question:
// whichever comes first wins, and the other is told so.
func TestWithdrawAndAnswerExcludeEachOther(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(2))
	q := out.QuestionIDs
	if _, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{q[0]}}); err != nil {
		t.Fatal(err)
	}
	_, err := f.Library.SendAnswers(ctx, f.owner, out.ThreadID, library.SendAnswersInput{SendID: "send-0001",
		Answers: []library.QueuedAnswer{{QuestionID: q[1], Text: "ok"}, {QuestionID: q[0], Choice: "A"}}})
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "already withdrawn; nothing was sent") {
		t.Fatalf("a send that answers a withdrawn question: %v", err)
	}
	if v := f.thread(t, out.ThreadID); len(v.Replies) != 0 {
		t.Fatalf("part of the send was stored: %+v", v.Replies)
	}
	if _, err := f.Library.Answer(ctx, f.owner, q[1], library.AnswerInput{Text: "ok"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{q[1]}}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("withdrawing after the answer: %v", err)
	}
}

// wantItems checks a post's answers after a choice, a rejection and a skip,
// with the fourth question still open.
func wantItems(t *testing.T, st library.PostAnswers, q []string) {
	t.Helper()
	for i, it := range st.Items {
		if it.QuestionID != q[i] || it.N != i+1 || it.Key != manyQuestions(4)[i].Key {
			t.Fatalf("item %d: %+v", i+1, it)
		}
	}
	if a := st.Items[0].Answer; a == nil || a.Choice != "B" {
		t.Errorf("item 1: %+v", st.Items[0])
	}
	if a := st.Items[1].Answer; a == nil || a.Decision != librarydomain.DecisionReject || a.Note != "No" {
		t.Errorf("item 2: %+v", st.Items[1])
	}
	if a := st.Items[2].Answer; a == nil || !a.Skipped || st.Items[3].Answer != nil || st.Items[3].Status != librarydomain.QuestionOpen {
		t.Errorf("items 3 and 4: %+v %+v", st.Items[2], st.Items[3])
	}
}

// The agent reads every answer of a post in one call, each with its key, and
// knows when nothing waits any more.
func TestPostAnswers(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(4))
	q := out.QuestionIDs
	st, err := f.Library.PostAnswers(ctx, f.a, out.PostID)
	if err != nil || st.Status != library.AnswersOpen || st.Open != 4 || len(st.Items) != 4 || st.ThreadID != out.ThreadID {
		t.Fatalf("before any answer: %+v %v", st, err)
	}
	f.send(t, out.ThreadID, library.SendAnswersInput{SendID: "send-0001", Answers: []library.QueuedAnswer{
		{QuestionID: q[0], Choice: "B"}, {QuestionID: q[1], Decision: librarydomain.DecisionReject, Text: "No"}, {QuestionID: q[2], Skip: true}}})
	st, err = f.Library.PostAnswers(ctx, f.a, out.PostID)
	if err != nil || st.Status != library.AnswersOpen || st.Open != 1 {
		t.Fatalf("with one left: %+v %v", st, err)
	}
	wantItems(t, st, q)
	if _, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{q[3]}}); err != nil {
		t.Fatal(err)
	}
	st, err = f.Library.PostAnswers(ctx, f.a, out.PostID)
	if err != nil || st.Status != library.AnswersClosed || st.Open != 0 || st.Items[3].Status != librarydomain.QuestionWithdrawn {
		t.Fatalf("with nothing left: %+v %v", st, err)
	}
	_, other := f.Session(t, f.mk, "session-2")
	if _, err := f.Library.PostAnswers(ctx, other, out.PostID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("another session reading the answers: %v", err)
	}
}

// At the same moment too: of an answer and a withdrawal exactly one is
// stored, and the question ends as that one says.
func TestWithdrawRacesAnswer(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(20))
	for _, id := range out.QuestionIDs {
		errs := make(chan error, 2)
		go func() {
			_, err := f.Library.Answer(ctx, f.owner, id, library.AnswerInput{Text: "ok"})
			errs <- err
		}()
		go func() {
			_, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{id}})
			errs <- err
		}()
		first, second := <-errs, <-errs
		if (first == nil) == (second == nil) {
			t.Fatalf("question %s: answer and withdrawal ended %v and %v, want exactly one stored", id, first, second)
		}
		if lost := errors.Join(first, second); !kernel.Is(lost, kernel.KindConflict) {
			t.Fatalf("the one that lost: %v", lost)
		}
	}
	v := f.thread(t, out.ThreadID)
	answered := 0
	for _, q := range v.Questions {
		switch q.Status {
		case librarydomain.QuestionAnswered:
			answered++
		case librarydomain.QuestionWithdrawn:
		default:
			t.Fatalf("question %s is %s", q.ID, q.Status)
		}
	}
	if len(v.Replies) != answered || v.Thread.Open != 0 {
		t.Fatalf("%d answered, %d replies, %d open", answered, len(v.Replies), v.Thread.Open)
	}
}
