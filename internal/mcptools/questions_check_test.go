package mcptools

import (
	"strings"
	"testing"
)

// A mistyped field in "$questions" is refused, as the CLI refuses it: else
// the question goes out without its choices and nobody hears of it.
func TestMistypedQuestionFieldIsRefused(t *testing.T) {
	cs, _ := connect(t, false)
	res := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note",
		"data": map[string]any{"body": "x", "$questions": []map[string]any{{"text": "Which?", "choise": []string{"A", "B"}}}}})
	if !res.IsError || !strings.Contains(text(res), "choise") {
		t.Fatalf("a post with an unknown question field was sent: %s", text(res))
	}
}
