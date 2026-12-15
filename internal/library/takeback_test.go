package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The owner takes an answer back before the agent picks it up: the reply is
// gone, the question is open again, and the agent never sees it (ADR-0006).
func TestTakeBackBeforePickUp(t *testing.T) {
	f := setup(t)
	ask, _ := f.Library.Ask(ctx, f.a, spec.AskInput{Title: "Task", Text: "Postgres?", Choices: []string{"yes", "no"}, RetryID: "q1"})
	ans, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, spec.AnswerInput{Choice: "yes"})
	if err != nil {
		t.Fatal(err)
	}
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); err != nil {
		t.Fatal(err)
	}
	if kinds := []string{(<-sub.C).Kind, (<-sub.C).Kind}; kinds[0] != spec.EventQuestionChanged || kinds[1] != spec.EventReplyTakenBack {
		t.Fatalf("events %v", kinds)
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, ask.QuestionID)
	if err != nil || st.Status != spec.QuestionOpen || st.Answer != nil {
		t.Fatalf("the question is open again: %+v %v", st, err)
	}
	if resp, _ := f.Library.Responses(ctx, f.a); len(resp.Items) != 0 {
		t.Fatalf("the agent never sees it: %+v", resp.Items)
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, ask.ThreadID)
	if len(v.Replies) != 0 || v.Thread.Open != 1 {
		t.Fatalf("the app shows the question open again: %+v", v)
	}
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, spec.AnswerInput{Choice: "no"}); err != nil {
		t.Fatalf("the owner answers again: %v", err)
	}
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("taking back twice: %v", err)
	}
}

// Once `wait` hands the answer over, or the agent acknowledges its inbox,
// the answer is picked up and can't be taken back.
func TestTakeBackAfterPickUpIsRefused(t *testing.T) {
	f := setup(t)
	ask, _ := f.Library.Ask(ctx, f.a, spec.AskInput{Title: "Task", Text: "Postgres?", RetryID: "q1"})
	ans, _ := f.Library.Answer(ctx, f.owner, ask.QuestionID, spec.AnswerInput{Text: "yes"})
	st, _, err := f.Library.QuestionState(ctx, f.a, ask.QuestionID)
	if err != nil || st.Answer == nil {
		t.Fatalf("%+v %v", st, err)
	}
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("after wait handed it over: %v", err)
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, ask.ThreadID)
	if !v.Replies[0].Delivered {
		t.Fatal("the app shows the agent has it")
	}

	show, _ := f.Library.Show(ctx, f.a, spec.ShowInput{Title: "Task", RetryID: "r1", Attachments: []spec.Attachment{f.progress(t)}})
	note, _ := f.Library.AddReply(ctx, f.owner, spec.ReplyInput{PostID: show.PostID, Kind: spec.ReplyNote, Text: "nice"})
	resp, _ := f.Library.Responses(ctx, f.a)
	if err := f.Library.Ack(ctx, f.a, resp.Cursor); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.TakeBack(ctx, f.owner, note.ReplyID); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("after the inbox was acknowledged: %v", err)
	}
	verdict, _ := f.Library.AddReply(ctx, f.owner, spec.ReplyInput{PostID: show.PostID, Kind: spec.ReplyVerdict, Verdict: spec.VerdictApprove})
	if err := f.Library.TakeBack(ctx, f.owner, verdict.ReplyID); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a verdict changes the status instead: %v", err)
	}
}

// A note taken back before pick-up is gone from the inbox; nothing reopens.
func TestTakeBackANote(t *testing.T) {
	f := setup(t)
	show, _ := f.Library.Show(ctx, f.a, spec.ShowInput{Title: "Task", RetryID: "r1", Attachments: []spec.Attachment{f.progress(t)}})
	note, _ := f.Library.AddReply(ctx, f.owner, spec.ReplyInput{PostID: show.PostID, Kind: spec.ReplyNote, Text: "typo"})
	if err := f.Library.TakeBack(ctx, f.owner, note.ReplyID); err != nil {
		t.Fatal(err)
	}
	if resp, _ := f.Library.Responses(ctx, f.a); len(resp.Items) != 0 {
		t.Fatalf("%+v", resp.Items)
	}
	evs, _ := f.Store.Events().ListEvents(ctx, f.owner, 0, 100)
	if last := evs[len(evs)-1]; last.Kind != spec.EventReplyTakenBack || last.RefID != note.ReplyID {
		t.Fatalf("the change is in the log: %+v", last)
	}
}
