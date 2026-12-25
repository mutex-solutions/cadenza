package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An artifact's row can tell its versions from the posts that only ask, so
// it names the version its tabs name.
func TestLibraryRowTellsVersionsFromQuestions(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	_, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: id, Title: "Ship it?", RetryID: "q1", Attachments: []library.AttachmentInput{
		{Template: library.DecisionTemplate, Data: []byte(`{"what":"Ship it?","why":"Tests pass."}`)}}})
	must(t, err)
	f.postTo(t, id, "Plan, again")
	it := f.page(t, library.Query{}).Items[0]
	if it.Posts != 3 || it.QuestionPosts != 1 {
		t.Fatalf("%d posts, %d only ask; want 3 and 1", it.Posts, it.QuestionPosts)
	}
}
