package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A retry of the same ask dedupes while the earlier question is open, but
// re-asking the same question after it was answered creates a new question.
func TestAskRetryOnlyWhileOpen(t *testing.T) {
	f := setup(t)
	in := library.AskInput{Text: "Ship it?", RetryID: "q1"}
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
