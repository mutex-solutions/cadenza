package notify_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestFirstPostAfterAnswerRings(t *testing.T) {
	for _, review := range []bool{true, false} {
		e, owner, a := setup(t)
		sub := e.Bus.Subscribe(100)
		defer sub.Close()
		p, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "post", Review: review, Attachments: []library.AttachmentInput{file(t, e, a)}})
		noErr(t, err)
		question := p.QuestionID
		answer := library.AnswerInput{Text: "shorter"}
		if review {
			answer.Verdict = librarydomain.VerdictRequestChanges
		} else {
			q, err := e.Library.Ask(ctx, a, library.AskInput{ThreadID: p.ThreadID, PostID: p.PostID, Text: "Ship?", RetryID: "ask"})
			noErr(t, err)
			question = q.QuestionID
		}
		drain(t, e, sub)
		_, err = e.Library.Answer(ctx, owner, question, answer)
		noErr(t, err)
		for _, id := range []string{"change", "progress"} {
			_, err = e.Library.Show(ctx, a, library.ShowInput{ThreadID: p.ThreadID, Title: "Plan", RetryID: id, Attachments: []library.AttachmentInput{file(t, e, a)}})
			noErr(t, err)
			drain(t, e, sub)
		}
		if n := len(e.Push.Messages()); n != 2 {
			t.Errorf("review=%v: %d sends, want 2", review, n)
		}
	}
}
