package library_test

import (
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
		if err != nil || again != second || len(f.thread(t, first.ThreadID).Posts) != 2 {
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
