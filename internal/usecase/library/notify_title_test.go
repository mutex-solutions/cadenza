package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The words for a notification are kept with each question of a post, so they
// are cut to a title's length. A longer one is no reason to refuse the work.
func TestANotificationsTitleIsKeptAsLongAsATitle(t *testing.T) {
	f := setup(t)
	long := strings.Repeat("ế", 5000)
	stored := func(id string) string {
		t.Helper()
		q, err := f.Store.Library().GetQuestion(ctx, f.owner, id)
		mustOK(t, err)
		return q.NotifyTitle
	}
	want := strings.Repeat("ế", library.MaxTitle)
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", Notify: long, RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)},
		Questions: []library.PostQuestion{{Text: "Ship?", Choices: []string{"yes", "no"}}, {Text: "When?", Choices: []string{"now", "later"}}}})
	mustOK(t, err)
	if len(show.QuestionIDs) != 2 {
		t.Fatalf("questions %v", show.QuestionIDs)
	}
	for _, id := range show.QuestionIDs {
		if got := stored(id); got != want {
			t.Errorf("a post's question keeps %d characters, want %d", len([]rune(got)), library.MaxTitle)
		}
	}
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{Title: "Plan", Text: "Ship?", Notify: long, RetryID: "q1"})
	mustOK(t, err)
	if got := stored(ask.QuestionID); got != want {
		t.Errorf("a question keeps %d characters, want %d", len([]rune(got)), library.MaxTitle)
	}
}
