package library_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (f *fixture) thread(t *testing.T, id string) library.ThreadView {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, id)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// A replacing question with new reasons gets a decision version of its own
// in the same artifact, so the owner never answers it beside the old ones.
func TestReplacingAskShowsItsNewReasons(t *testing.T) {
	for _, review := range []bool{false, true} {
		f := setup(t)
		first, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Next stage?", Why: "stage A", IfYes: "run A", IfNo: "pause A",
			Review: review, RetryID: "q1", RequireContext: true})
		if err != nil {
			t.Fatal(err)
		}
		in := library.AskInput{Text: "Stage B?", Why: "stage B", IfYes: "run B", IfNo: "pause B", Review: review,
			Replaces: first.QuestionID, RetryID: "q2", RequireContext: true}
		second, err := f.Library.Ask(ctx, f.a, in)
		if err != nil || second.ThreadID != first.ThreadID {
			t.Fatalf("review %t: %+v %v", review, second, err)
		}
		v := f.thread(t, first.ThreadID)
		q := questionView(t, f, first.ThreadID, second.QuestionID)
		if len(v.Posts) != 2 || q.PostID != v.Posts[1].ID || q.Status != librarydomain.QuestionOpen {
			t.Fatalf("review %t: %d posts, question %+v", review, len(v.Posts), q)
		}
		data := string(v.Posts[1].Attachments[0].Data)
		for _, want := range []string{"stage B", "run B", "pause B"} {
			if !strings.Contains(data, want) {
				t.Errorf("review %t: the new version lacks %q: %s", review, want, data)
			}
		}
		if old := questionView(t, f, first.ThreadID, first.QuestionID); old.Status != librarydomain.QuestionReplaced || old.ReplacedBy != second.QuestionID {
			t.Errorf("review %t: old question %+v", review, old)
		}
		again, err := f.Library.Ask(ctx, f.a, in)
		if err != nil || !reflect.DeepEqual(again, second) || len(f.thread(t, first.ThreadID).Posts) != 2 {
			t.Errorf("review %t: a retry gave %+v %v", review, again, err)
		}
	}
}

// Without new reasons a replacing question stays as it was: no new version.
func TestReplacingAskWithoutReasonsAddsNoVersion(t *testing.T) {
	f := setup(t)
	first, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Next?", Why: "A", IfYes: "a", IfNo: "b", RetryID: "q1", RequireContext: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Next, now?", Replaces: first.QuestionID, RetryID: "q2", RequireContext: true}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.thread(t, first.ThreadID).Posts); n != 1 {
		t.Fatalf("%d posts, want 1", n)
	}
}

// A replacing question that is refused leaves no decision version behind.
func TestRefusedReplacingAskPostsNothing(t *testing.T) {
	f := setup(t)
	reasons := func(in library.AskInput) library.AskInput {
		in.Text, in.Why, in.IfYes, in.IfNo, in.RequireContext = "Next?", "A", "a", "b", true
		return in
	}
	first, err := f.Library.Ask(ctx, f.a, reasons(library.AskInput{RetryID: "q1"}))
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.Library.Ask(ctx, f.a, reasons(library.AskInput{RetryID: "q2"}))
	if err != nil {
		t.Fatal(err)
	}
	refuse := func(what string, in library.AskInput, kind kernel.Kind) {
		t.Helper()
		if _, err := f.Library.Ask(ctx, f.a, in); !kernel.Is(err, kind) {
			t.Errorf("%s: %v, want %s", what, err, kind)
		}
	}
	refuse("a missing question", reasons(library.AskInput{Replaces: "q_missing", RetryID: "q3"}), kernel.KindNotFound)
	refuse("another artifact", reasons(library.AskInput{Replaces: first.QuestionID, ThreadID: other.ThreadID, RetryID: "q4"}), kernel.KindInvalid)
	refuse("a new artifact", reasons(library.AskInput{Replaces: first.QuestionID, NewThread: true, RetryID: "q5"}), kernel.KindInvalid)
	refuse("only --if-yes", library.AskInput{Text: "Next?", IfYes: "a", Replaces: first.QuestionID, RetryID: "q6", RequireContext: true}, kernel.KindInvalid)
	if err := f.Library.Dismiss(ctx, f.owner, first.QuestionID); err != nil {
		t.Fatal(err)
	}
	refuse("a closed question", reasons(library.AskInput{Replaces: first.QuestionID, RetryID: "q7"}), kernel.KindConflict)
	for _, id := range []string{first.ThreadID, other.ThreadID} {
		if n := len(f.thread(t, id).Posts); n != 1 {
			t.Errorf("artifact %s has %d posts, want 1", id, n)
		}
	}
}

// answeredAtRead has the owner answer a question right after its first read.
type answeredAtRead struct {
	library.Store
	answer func()
}

func (s *answeredAtRead) GetQuestion(ctx context.Context, owner kernel.OwnerID, id string) (*library.Question, error) {
	q, err := s.Store.GetQuestion(ctx, owner, id)
	runOnce(&s.answer)
	return q, err
}

func (s *answeredAtRead) InTx(ctx context.Context, fn func(library.Repo) error) error {
	runOnce(&s.answer)
	return s.Store.InTx(ctx, fn)
}

// The owner answers the old question while its replacement is on its way: the
// ask is refused, and the owner's artifact stays as it was.
func TestReplacingAnAnsweredQuestionPostsNothing(t *testing.T) {
	f := setup(t)
	old, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Next?", Title: "Task", RetryID: "q1"})
	mustOK(t, err)
	store := &answeredAtRead{Store: f.Store.Library(), answer: func() {
		_, err := f.Library.Answer(ctx, f.owner, old.QuestionID, library.AnswerInput{Text: "go"})
		mustOK(t, err)
	}}
	_, err = serviceWithStore(f, store).Ask(ctx, f.a, library.AskInput{Text: "Next, now?", Why: "news", IfYes: "a", IfNo: "b",
		Replaces: old.QuestionID, RetryID: "q2"})
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("replacing an answered question: %v", err)
	}
	if v := f.thread(t, old.ThreadID); len(v.Posts) != 0 || len(v.Questions) != 1 {
		t.Fatalf("the refused ask left %d versions and %d questions", len(v.Posts), len(v.Questions))
	}
}

// lateStore runs winner once, right after the first lookup by retry id of a
// question or a post found nothing: a retry that finishes while this call is
// on its way.
type lateStore struct {
	library.Store
	afterQuestion, afterPost func()
}

func runOnce(f *func()) {
	if run := *f; run != nil {
		*f = nil
		run()
	}
}

func (s *lateStore) GetQuestionByRetry(ctx context.Context, owner kernel.OwnerID, session, retryID string) (*library.Question, error) {
	q, err := s.Store.GetQuestionByRetry(ctx, owner, session, retryID)
	runOnce(&s.afterQuestion)
	return q, err
}

func (s *lateStore) GetPostByRetry(ctx context.Context, owner kernel.OwnerID, session, retryID string, prior ...string) (*library.Post, error) {
	p, err := s.Store.GetPostByRetry(ctx, owner, session, retryID, prior...)
	runOnce(&s.afterPost)
	return p, err
}

// Two retries of one ask that run together are one question, wherever the
// second is when the first finishes. Another ask on the question the first
// closed is still refused.
func TestConcurrentRetriesOfAnAskAreOneQuestion(t *testing.T) {
	for _, late := range []string{"question", "post"} {
		for _, replaces := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, replaces %t", late, replaces), func(t *testing.T) {
				f := setup(t)
				reasons := library.AskInput{Text: "Next?", Why: "A", IfYes: "a", IfNo: "b", RetryID: "q1", RequireContext: true}
				first, err := f.Library.Ask(ctx, f.a, reasons)
				if err != nil {
					t.Fatal(err)
				}
				in := reasons
				in.RetryID = "cli-2"
				if replaces {
					in.Replaces = first.QuestionID
				}
				var won library.AskOutput
				winner := func() {
					if won, err = f.Library.Ask(ctx, f.a, in); err != nil {
						t.Fatal(err)
					}
				}
				store := &lateStore{Store: f.Store.Library()}
				if late == "question" {
					store.afterQuestion = winner
				} else {
					store.afterPost = winner
				}
				lost, err := serviceWithStore(f, store).Ask(ctx, f.a, in)
				if err != nil || !reflect.DeepEqual(lost, won) || won.QuestionID == "" {
					t.Fatalf("the second got %+v %v, want %+v", lost, err, won)
				}
				if v := f.thread(t, won.ThreadID); replaces && (len(v.Posts) != 2 || len(v.Questions) != 2) {
					t.Fatalf("%d posts and %d questions, want 2 and 2", len(v.Posts), len(v.Questions))
				}
				other := in
				other.RetryID, other.Replaces = "cli-3", first.QuestionID
				if _, err := f.Library.Ask(ctx, f.a, other); replaces && !kernel.Is(err, kernel.KindConflict) {
					t.Fatalf("another ask on a closed question: %v", err)
				}
			})
		}
	}
}

// A review has two answers of its own: the refusal names what each needs and
// no choices, which a review refuses.
func TestAReviewIsToldItsTwoOutcomes(t *testing.T) {
	f := setup(t)
	_, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Ship it?", Why: "all green", RetryID: "q1", Review: true, RequireContext: true})
	var e *kernel.Error
	if !errors.As(err, &e) || strings.Contains(e.Msg+e.Fix, "choice") || !strings.Contains(e.Fix, "--if-yes") || !strings.Contains(e.Fix, "--if-no") {
		t.Fatalf("got %v", err)
	}
}

// A question without choices is taken as yes or no: the refusal says so and
// names both ways on, as an agent may have meant an open question.
func TestAQuestionWithoutChoicesIsToldBothWays(t *testing.T) {
	f := setup(t)
	_, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "What port?", Why: "8080 is taken", RetryID: "q1", RequireContext: true})
	var e *kernel.Error
	if !errors.As(err, &e) || !strings.Contains(e.Msg, "without choices") || !strings.Contains(e.Fix, "--choice") || !strings.Contains(e.Fix, "--if-yes") {
		t.Fatalf("got %v", err)
	}
}
