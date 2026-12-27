package notify_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestSummaryCountsOnlyOpenQuestions(t *testing.T) {
	for _, all := range []bool{true, false} {
		e, owner, a := setup(t)
		sub := e.Bus.Subscribe(100)
		defer sub.Close()
		set := notifydomain.DefaultPreferences()
		set.Quiet = notifydomain.QuietHours{On: true, Start: "08:00", End: "10:00", TimeZone: "UTC"}
		_, err := e.Notify.SaveSettings(ctx, owner, set)
		noErr(t, err)
		for _, id := range []string{"one", "two"} {
			q, err := e.Library.Ask(ctx, a, library.AskInput{Title: "Plan", Text: "Ship?", NewThread: true, RetryID: id})
			noErr(t, err)
			drain(t, e, sub)
			if id == "one" {
				_, err = e.Library.Answer(ctx, owner, q.QuestionID, library.AnswerInput{Text: "yes"})
				noErr(t, err)
			} else if all {
				_, err = e.Library.Withdraw(ctx, a, library.WithdrawInput{IDs: []string{q.QuestionID}})
				noErr(t, err)
			}
		}
		e.Clock.Advance(time.Hour)
		noErr(t, e.Notify.Tick(ctx))
		ms := e.Push.Messages()
		if all && len(ms) != 0 || !all && (len(ms) != 1 || !strings.HasPrefix(ms[0].Body, "1 notification ")) {
			t.Errorf("all settled=%v: %d summaries, want only open questions", all, len(ms))
		}
	}
}
