package library

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
)

// A question an agent asks on your canvas is no version of it.
func TestCanvasVersionLeavesOutQuestions(t *testing.T) {
	r := PageRow{QuestionPosts: 1}
	r.Kind, r.Posts = librarydomain.KindCanvas, 3
	if v := rowExtras(r, RowFacts{}).CanvasVersion; v == nil || *v != 2 {
		t.Fatalf("canvas version %v, want 2", v)
	}
}
