package mcphttp_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The ask an empty inbox names after a session ended is a call that works
// with just the arguments it names.
func TestTheInboxAdviceWorksOverMCP(t *testing.T) {
	e, srv, _ := setup(t)
	laptop := e.Machine(t, "laptop")
	sk, _ := e.Session(t, laptop, "before-clear")
	first := connect(t, srv.URL, sk)
	out, isErr := call(t, first, "ask", map[string]any{"text": "Ship Monday?", "why": "ready", "if_yes": "I ship", "if_no": "I wait"})
	var asked spec.AskOutput
	if err := json.Unmarshal([]byte(out), &asked); isErr || err != nil {
		t.Fatalf("ask: %s", out)
	}
	owner, _ := e.Owner(t)
	if _, err := e.Library.Answer(context.Background(), owner, asked.QuestionID, library.AnswerInput{Text: "yes"}); err != nil {
		t.Fatal(err)
	}
	sk, _ = e.Session(t, laptop, "after-clear")
	next := connect(t, srv.URL, sk)
	out, _ = call(t, next, "inbox", map[string]any{})
	var inbox spec.ResponsesOutput
	if err := json.Unmarshal([]byte(out), &inbox); err != nil {
		t.Fatalf("inbox: %s", out)
	}
	_, advice, _ := strings.Cut(inbox.NextStep, "call ask with ")
	advice, _, _ = strings.Cut(advice, ", and say")
	args := map[string]any{}
	for _, m := range regexp.MustCompile(`"(\w+)"`).FindAllStringSubmatch(advice, -1) {
		args[m[1]] = "words"
	}
	var again spec.AskOutput
	out, isErr = call(t, next, "ask", args)
	if err := json.Unmarshal([]byte(out), &again); isErr || err != nil || again.QuestionID == "" || again.ThreadID == asked.ThreadID {
		t.Fatalf("ask with %v, as %q says: %s", args, inbox.NextStep, out)
	}
}
