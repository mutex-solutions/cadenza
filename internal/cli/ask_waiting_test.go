package cli

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// --waiting on a question already asked is the same question, also for a
// server that can't mark it yet: it returns the first.
func TestWaitingIsNoOtherQuestion(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/questions", spec.AskOutput{QuestionID: "q_1", ThreadID: "t_1"})
	ask := func(more ...string) spec.AskInput {
		t.Helper()
		if r := f.run("", append([]string{"ask", "Ship 2?", "--why", "w", "--if-yes", "a", "--if-no", "b"}, more...)...); r.code != 0 {
			t.Fatal(r.errOut.String())
		}
		var in spec.AskInput
		f.body("POST /api/v1/questions", &in)
		return in
	}
	first, blocked, other := ask(), ask("--waiting"), ask("--choice", "x", "--choice", "y")
	if first.RetryID != blocked.RetryID || !blocked.Waiting || first.Waiting || other.RetryID == first.RetryID {
		t.Errorf("CLI: %+v\n%+v", first, blocked)
	}
	args := mcptools.AskArgs{Text: "Ship 2?", Why: "w", IfYes: "a", IfNo: "b"}
	one := args.Input()
	args.Waiting = true
	if two := args.Input(); one.RetryID != two.RetryID || !two.Waiting {
		t.Errorf("MCP: %+v\n%+v", one, two)
	}
}
