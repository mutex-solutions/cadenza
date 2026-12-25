package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The answer to the maker's question goes to the maker: another session that
// waits on that question is refused and gets none of it, also one the owner
// lets edit, which reads decisions with the artifact instead.
func TestAWaitOnTheMakersQuestionIsTheMakers(t *testing.T) {
	f := setupTogether(t)
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, Text: "Round or square?", RetryID: "ask-1"})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Text: "round"})
	mustOK(t, err)
	refused := func(who string) {
		t.Helper()
		if st, _, err := f.Library.QuestionState(ctx, f.ed, ask.QuestionID); !kernel.Is(err, kernel.KindForbidden) || st.Answer != nil {
			t.Fatalf("%s got %+v, %v; want a refusal", who, st.Answer, err)
		}
	}
	refused("a session that may not edit")
	f.allowEdit(t, f.ed)
	refused("a session that may edit")
	st, _, err := f.Library.QuestionState(ctx, f.a, ask.QuestionID)
	mustOK(t, err)
	if st.Answer == nil || st.Answer.Text != "round" {
		t.Fatalf("the maker got %+v, want its answer", st)
	}
}
