package specmap

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The apps take the posts that only ask off a row's count, so the row must
// carry their number out of the server.
func TestALibraryRowCarriesItsQuestionPosts(t *testing.T) {
	v := library.Item{}
	v.QuestionPosts = 2
	if got := LibraryItemToSpec(v).QuestionPosts; got != 2 {
		t.Fatalf("the row says %d question posts, want 2", got)
	}
}
