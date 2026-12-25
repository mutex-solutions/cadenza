package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A version put back over one that waits for a review closes that review, as
// any new version does, and the waiting agent hears it: an OK would otherwise
// be for work that is no longer the latest. A question that isn't a review
// stays open.
func TestPutBackClosesAnOpenReview(t *testing.T) {
	f := setup(t)
	first := showRound(t, f, "", "r1", false)
	second := showRound(t, f, first.ThreadID, "r2", true)
	asked, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: first.ThreadID, PostID: second.PostID, Text: "Blue or green?", RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	out, err := f.Library.PutBack(ctx, f.owner, first.ThreadID, library.PutBackInput{Version: 1, BaseVersion: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !sawEvent(sub, eventlogdomain.EventQuestionChanged, first.ThreadID, second.QuestionID) {
		t.Error("nobody was told that the review closed")
	}
	if q := questionView(t, f, first.ThreadID, second.QuestionID); q.Status != librarydomain.QuestionReplaced || q.ReplacedBy != out.PostID {
		t.Errorf("the review of version 2 is %+v, want replaced by %s", q, out.PostID)
	}
	if q := questionView(t, f, first.ThreadID, asked.QuestionID); q.Status != librarydomain.QuestionOpen {
		t.Errorf("the other question is %q, want open", q.Status)
	}
	w, _, err := f.Library.QuestionState(ctx, f.a, second.QuestionID)
	if err != nil || w.Status != librarydomain.QuestionReplaced || w.ReplacedBy != out.PostID {
		t.Errorf("the waiting agent sees %+v %v, want replaced", w, err)
	}
}
