package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestAskRetryUntilPickup(t *testing.T) {
	f := setup(t)
	in := library.AskInput{Text: "Ship it?", Why: "Ready", IfYes: "Ship", IfNo: "Hold", RetryID: "cli-auto-test"}
	first, err := f.Library.Ask(ctx, f.a, in)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := f.Library.Ask(ctx, f.a, in)
	if err != nil || retry.QuestionID != first.QuestionID {
		t.Fatalf("a retry while open must return the same question: %+v %v", retry, err)
	}
	ans, err := f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{Text: "yes"})
	if err != nil {
		t.Fatal(err)
	}
	checkConcurrentRetries(t, f, in, first)
	// The owner takes the answer back between the question and answer reads.
	store := &lateStore{Store: f.Store.Library(), afterQuestion: func() {
		if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); err != nil {
			t.Fatal(err)
		}
	}}
	again, err := serviceWithStore(f, store).Ask(ctx, f.a, in)
	if err != nil || again.QuestionID != first.QuestionID {
		t.Fatalf("retry after take back: %+v %v", again, err)
	}
	ans, err = f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{Text: "no"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Library.PickUp(ctx, f.a, []string{ans.ReplyID}); err != nil {
		t.Fatal(err)
	}
	checkAskAfterPickup(t, f, in, first)
}

func checkConcurrentRetries(t *testing.T, f *fixture, in library.AskInput, first library.AskOutput) {
	t.Helper()
	start := make(chan struct{})
	results := make(chan library.AskOutput, 2)
	for range 2 {
		go func() {
			<-start
			got, err := f.Library.Ask(ctx, f.a, in)
			if err != nil {
				t.Error(err)
			}
			results <- got
		}()
	}
	close(start)
	for range 2 {
		if got := <-results; got.QuestionID != first.QuestionID || got.ThreadID != first.ThreadID {
			t.Errorf("retry before pickup: got %+v, want %+v", got, first)
		}
	}
}

func checkAskAfterPickup(t *testing.T, f *fixture, in library.AskInput, first library.AskOutput) {
	t.Helper()
	second, err := f.Library.Ask(ctx, f.a, in)
	if err != nil {
		t.Fatal(err)
	}
	if second.QuestionID == first.QuestionID {
		t.Fatal("re-asking after pickup must create a new question")
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, second.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionOpen || st.Answer != nil {
		t.Fatalf("the new question must be open without the old answer: %+v %v", st, err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{Text: "actually yes", Again: true}); err != nil {
		t.Fatal(err)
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
	ans, err := f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{Text: "yes"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Library.PickUp(ctx, f.a, []string{ans.ReplyID}); err != nil {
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

// A retry id has the length the caller may send, whatever is stored with it,
// and asking again with it finds the first question.
func TestAskTakesARetryIDUpToTheLimit(t *testing.T) {
	f := setup(t)
	in := library.AskInput{Text: "Ship it?", Why: "Ready", IfYes: "Ship", IfNo: "Hold"}
	for _, n := range []int{119, 120, library.MaxRetryID} {
		in.RetryID = strings.Repeat("x", n)
		first, err := f.Library.Ask(ctx, f.a, in)
		if err != nil {
			t.Fatalf("%d characters: %v", n, err)
		}
		again, err := f.Library.Ask(ctx, f.a, in)
		if err != nil || again.QuestionID != first.QuestionID {
			t.Fatalf("%d characters again: %+v %v, want %s", n, again, err, first.QuestionID)
		}
		// Its version keeps the name earlier servers gave it, so their retries match.
		p, err := f.Store.Library().GetPostByRetry(ctx, f.owner, f.a.SessionID, "decision:"+in.RetryID)
		if err != nil || p.ThreadID != first.ThreadID {
			t.Fatalf("%d characters: the stored version %+v %v", n, p, err)
		}
	}
	in.RetryID = strings.Repeat("x", library.MaxRetryID+1)
	if _, err := f.Library.Ask(ctx, f.a, in); !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "129 characters") {
		t.Fatalf("one over the limit: %v", err)
	}
}
