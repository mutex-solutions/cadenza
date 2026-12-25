package library

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/template"
)

// Pages stay shareable work even when the post asks something; a single
// filled template that asks is only its question.
func TestPagesAreNeverOnlyAQuestion(t *testing.T) {
	if questionPost([]Attachment{{Template: template.LayoutName}}, true) {
		t.Error("pages with a question were taken for a question alone")
	}
	if !questionPost([]Attachment{{Template: "options"}}, true) {
		t.Error("an options post is only its question")
	}
}
