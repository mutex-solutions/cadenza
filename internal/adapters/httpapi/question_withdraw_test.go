// A stale app can still show a withdrawn question; its answer must not reach the agent.
package httpapi_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestQuestionWithdrawAgainstOldApp(t *testing.T) {
	d := newQuestionDesk(t)
	d.cliVersion = "0.3.5"
	p, first, last := d.pair(t)
	d.must(t, d.owner, "questions/"+last+"/answer", spec.AnswerInput{Text: "Tall"}, nil)
	before := d.seq(t)
	if code := d.call(t, d.agent, "questions/withdraw", questionFields{"ids": []string{first, last}}, nil); code != 409 {
		t.Fatalf("withdraw an answered item: %d", code)
	}
	if v := d.view(t, p.ThreadID); v.Thread.Open != 1 || d.seq(t) != before {
		t.Fatalf("withdrawn in part: %+v", v)
	}
	var out struct{ Withdrawn, Already []string }
	d.must(t, d.agent, "questions/withdraw", questionFields{"ids": []string{p.PostID}}, &out)
	if !slices.Equal(out.Withdrawn, []string{first}) {
		t.Fatalf("withdraw by post: %+v", out)
	}
	events := d.events(t, before)
	if len(events) != 1 || events[0].Kind != spec.EventQuestionChanged || events[0].RefID != first {
		t.Errorf("withdraw events: %+v", events)
	}
	before = d.seq(t)
	var retry struct{ Already []string }
	d.must(t, d.agent, "questions/withdraw", questionFields{"ids": []string{first}}, &retry)
	if !slices.Equal(retry.Already, []string{first}) || d.seq(t) != before {
		t.Errorf("withdraw retry: %+v", retry)
	}
	if code := d.call(t, d.owner, "questions/"+first+"/answer", spec.AnswerInput{Text: "Wide"}, nil); code != 409 {
		t.Errorf("old card submitted after withdrawal: %d", code)
	}
	d.checkWithdrawnHistory(t, p.ThreadID, first, last)
	d.withoutAnswer(t, first, "withdrawn")
	d.cliVersion = "0.3.3"
	d.withoutAnswer(t, first, "dismissed")
}

func (d questionDesk) checkWithdrawnHistory(t *testing.T, thread, first, last string) {
	t.Helper()
	v := d.view(t, thread)
	if v.Thread.Open != 0 || len(v.Questions) != 2 || len(v.Replies) != 1 || v.Replies[0].QuestionID != last {
		t.Fatalf("history: %+v", v)
	}
	for _, q := range v.Questions {
		if q.Status == "open" || q.ID == first && q.Status != "withdrawn" {
			t.Errorf("card: %+v", q)
		}
	}
	if got := d.inbox(t); len(got.Items) != 1 || got.Items[0].QuestionID != last || got.Items[0].Text != "Tall" {
		t.Errorf("agent received: %+v", got)
	}
}
