package mcphttp

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The owner takes an answer back between the read of the inbox and its
// pick-up: the agent gets what was sent instead, and that one stays.
func TestTheInboxGivesNothingTakenBackAtThePickUp(t *testing.T) {
	w := newAskedWait(t)
	first := w.answer(t, library.AnswerInput{Text: "go ahead"})
	second := ""
	s := w.watch()
	s.beforePickUp = func() {
		must(t, w.Library.TakeBack(t.Context(), w.owner, first))
		second = w.answer(t, library.AnswerInput{Text: "stop"})
	}
	out, err := w.b.Responses(t.Context(), func(context.Context, any) {})
	must(t, err)
	items := out.(spec.ResponsesOutput).Items
	if second == "" || len(items) != 1 || items[0].ID != second || items[0].Text != "stop" {
		t.Fatalf("the inbox gives %+v", items)
	}
	if err := w.Library.TakeBack(t.Context(), w.owner, second); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "the agent already has your reply") {
		t.Errorf("taking back what the agent has: %v", err)
	}
}
