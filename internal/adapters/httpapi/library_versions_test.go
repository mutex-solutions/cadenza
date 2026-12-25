package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestLibraryReportsQuestionPostsOverHTTP(t *testing.T) {
	h, owner, agent, ids := libraryHarness(t)
	h.mustCall(t, "POST", "/api/v1/questions", agent, spec.AskInput{
		ThreadID: ids[0], Text: "Ship it?", Why: "Tests pass.", Choices: []string{"Ship", "Wait"}, RetryID: "ship",
	}, nil)
	var page spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library", owner, nil, &page)
	for _, row := range page.Items {
		if row.ID == ids[0] {
			if row.Posts != 2 || row.QuestionPosts != 1 {
				t.Fatalf("library returned %d posts, %d question posts; want 2 and 1", row.Posts, row.QuestionPosts)
			}
			return
		}
	}
	t.Fatal("artifact missing from library")
}
