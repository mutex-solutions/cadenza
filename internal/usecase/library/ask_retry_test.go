package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An automatic retry id dedupes while the earlier question is open, but
// re-asking the same question after it was answered creates a new question.
func TestAskRetryOnlyWhileOpen(t *testing.T) {
	f := setup(t)
	in := library.AskInput{Text: "Ship it?", RetryID: "cli-auto-test"}
	first, err := f.Library.Ask(ctx, f.a, in)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := f.Library.Ask(ctx, f.a, in)
	if err != nil || retry.QuestionID != first.QuestionID {
		t.Fatalf("a retry while open must return the same question: %+v %v", retry, err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{Text: "yes"}); err != nil {
		t.Fatal(err)
	}
	second, err := f.Library.Ask(ctx, f.a, in)
	if err != nil {
		t.Fatal(err)
	}
	if second.QuestionID == first.QuestionID {
		t.Fatal("re-asking after an answer must create a new question")
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, second.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionOpen || st.Answer != nil {
		t.Fatalf("the new question must be open without the old answer: %+v %v", st, err)
	}
	retry2, err := f.Library.Ask(ctx, f.a, in)
	if err != nil || retry2.QuestionID != second.QuestionID {
		t.Fatalf("a retry of the re-ask must return the new question: %+v %v", retry2, err)
	}
}

// An explicit retry id stays idempotent even after the question was
// answered, so a lost response can be retried without a duplicate question.
func TestAskExplicitRetryIDStaysIdempotentAfterAnswer(t *testing.T) {
	f := setup(t)
	in := library.AskInput{Text: "Ship it?", RetryID: "my-explicit-id"}
	first, err := f.Library.Ask(ctx, f.a, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{Text: "yes"}); err != nil {
		t.Fatal(err)
	}
	again, err := f.Library.Ask(ctx, f.a, in)
	if err != nil || again.QuestionID != first.QuestionID {
		t.Fatalf("explicit retry id after answer must replay: %+v %v", again, err)
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, first.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionAnswered {
		t.Fatalf("question state: %+v %v", st, err)
	}
}

// Asking an open question again and saying now that you are blocked marks it;
// asking it once more without that takes nothing back.
func TestAskAgainMarksTheQuestionAsWaiting(t *testing.T) {
	f := setup(t)
	in := library.AskInput{Text: "Ship it?", RetryID: "cli-auto-test"}
	first, err := f.Library.Ask(ctx, f.a, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, waiting := range []bool{true, true, false} {
		in.Waiting = waiting
		again, err := f.Library.Ask(ctx, f.a, in)
		if err != nil || again.QuestionID != first.QuestionID {
			t.Fatalf("waiting %v: %+v %v", waiting, again, err)
		}
		q, err := f.Store.Library().GetQuestion(ctx, f.a.Owner, first.QuestionID)
		if err != nil || !q.Waiting || !q.Open() {
			t.Fatalf("waiting %v: %+v %v", waiting, q, err)
		}
	}
}
