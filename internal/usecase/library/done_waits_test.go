package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// done says which of the session's questions still wait: the agent stops
// after it, and nobody else would fetch the answers.
func TestDoneNamesTheQuestionsThatStillWait(t *testing.T) {
	f := setup(t)
	first, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)},
		Questions: []library.PostQuestion{{Text: "One?"}, {Text: "Two?"}}})
	mustOK(t, err)
	f.Clock.Advance(1)
	second, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", ThreadID: first.ThreadID, RetryID: "r2",
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: []library.PostQuestion{{Text: "Three?"}}})
	mustOK(t, err)
	out, err := f.Library.Done(ctx, f.a, first.ThreadID, "")
	mustOK(t, err)
	if out.OpenQuestions != 3 || !strings.Contains(out.NextStep, "3 questions still wait") || !strings.Contains(out.NextStep, "`cadenza wait "+second.PostID+"`") ||
		!strings.Contains(out.NextStep, "`cadenza withdraw "+second.PostID+"`") || !strings.Contains(out.NextStep, "the same for "+first.PostID) {
		t.Fatalf("done said %+v", out)
	}
	_, err = f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{first.PostID, second.PostID}})
	mustOK(t, err)
	if out, err = f.Library.Done(ctx, f.a, first.ThreadID, ""); err != nil || out.OpenQuestions != 0 || out.NextStep != "" {
		t.Fatalf("with nothing open: %+v, %v", out, err)
	}
}

// One refusal names everything a question on its own needs, so the second
// try goes through.
func TestAskWithoutContextSaysEverythingOnce(t *testing.T) {
	f := setup(t)
	for name, c := range map[string]struct {
		in         library.AskInput
		want, omit []string
	}{
		"no choices": {library.AskInput{Text: "Which port?"}, []string{"--why", "--choice", "--if-yes", "--if-no"}, nil},
		"choices":    {library.AskInput{Text: "Which port?", Choices: []string{"1", "2"}}, []string{"--why"}, []string{"--choice", "--if-yes"}},
		"review":     {library.AskInput{Text: "OK?", Review: true}, []string{"--why", "--if-yes", "--if-no"}, []string{"--choice"}},
		"yes and no": {library.AskInput{Text: "OK?", IfYes: "a", IfNo: "b"}, []string{"--why"}, []string{"--choice", "--if-yes"}},
	} {
		c.in.RetryID, c.in.RequireContext = name, true
		_, err := f.Library.Ask(ctx, f.a, c.in)
		if !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
		for _, w := range c.want {
			if !strings.Contains(fixOf(err), w) {
				t.Errorf("%s: the fix lacks %s: %s", name, w, fixOf(err))
			}
		}
		for _, w := range c.omit {
			if strings.Contains(fixOf(err), w) {
				t.Errorf("%s: the fix names %s, which isn't missing: %s", name, w, fixOf(err))
			}
		}
	}
}
