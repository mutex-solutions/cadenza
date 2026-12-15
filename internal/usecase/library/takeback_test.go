package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The owner takes an answer back before the agent picks it up: the reply is
// gone, the question is open again, and the agent never sees it (ADR-0006).
func TestTakeBackBeforePickUp(t *testing.T) {
	f := setup(t)
	ask, _ := f.Library.Ask(ctx, f.a, library.AskInput{Title: "Task", Text: "Postgres?", Choices: []string{"yes", "no"}, RetryID: "q1"})
	ans, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "yes"})
	if err != nil {
		t.Fatal(err)
	}
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); err != nil {
		t.Fatal(err)
	}
	if kinds := []string{(<-sub.C).Kind, (<-sub.C).Kind}; kinds[0] != eventlogdomain.EventQuestionChanged || kinds[1] != eventlogdomain.EventReplyTakenBack {
		t.Fatalf("events %v", kinds)
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, ask.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionOpen || st.Answer != nil {
		t.Fatalf("the question is open again: %+v %v", st, err)
	}
	if resp, _ := f.Library.Responses(ctx, f.a); len(resp.Items) != 0 {
		t.Fatalf("the agent never sees it: %+v", resp.Items)
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, ask.ThreadID)
	if len(v.Replies) != 0 || v.Thread.Open != 1 {
		t.Fatalf("the app shows the question open again: %+v", v)
	}
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "no"}); err != nil {
		t.Fatalf("the owner answers again: %v", err)
	}
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("taking back twice: %v", err)
	}
}

// Once the agent acknowledges an answer (as `cadenza wait` does after
// saving its files) or its inbox, it is picked up and can't be taken back.
func TestTakeBackAfterPickUpIsRefused(t *testing.T) {
	f := setup(t)
	ask, _ := f.Library.Ask(ctx, f.a, library.AskInput{Title: "Task", Text: "Postgres?", RetryID: "q1"})
	ans, _ := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Text: "yes"})
	st, _, err := f.Library.QuestionState(ctx, f.a, ask.QuestionID)
	if err != nil || st.Answer == nil {
		t.Fatalf("%+v %v", st, err)
	}
	if err := f.Library.AckReplies(ctx, f.a, 0, []string{st.Answer.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("after the agent acknowledged it: %v", err)
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, ask.ThreadID)
	if !v.Replies[0].Delivered {
		t.Fatal("the app shows the agent has it")
	}

	show, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Task", RetryID: "r1", Attachments: []library.AttachmentInput{f.progress(t)}})
	note, _ := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyNote, Text: "nice"})
	resp, _ := f.Library.Responses(ctx, f.a)
	if err := f.Library.Ack(ctx, f.a, resp.Cursor); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.TakeBack(ctx, f.owner, note.ReplyID); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("after the inbox was acknowledged: %v", err)
	}
	verdict, _ := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyVerdict, Verdict: librarydomain.VerdictApprove})
	if err := f.Library.TakeBack(ctx, f.owner, verdict.ReplyID); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a verdict changes the status instead: %v", err)
	}
}

// Taken back after `wait` handed it over but before the acknowledgement:
// the acknowledgement fails with "not found", which the CLI reads as "the
// question is open again", so the agent never acts on it.
func TestAcknowledgingATakenBackAnswerFails(t *testing.T) {
	f := setup(t)
	ask, _ := f.Library.Ask(ctx, f.a, library.AskInput{Title: "Task", Text: "Postgres?", RetryID: "q1"})
	ans, _ := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Text: "yes"})
	if st, _, _ := f.Library.QuestionState(ctx, f.a, ask.QuestionID); st.Answer == nil {
		t.Fatal("wait hands the answer over")
	}
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); err != nil {
		t.Fatalf("not picked up yet: %v", err)
	}
	if err := f.Library.AckReplies(ctx, f.a, 0, []string{ans.ReplyID}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("acknowledging what was taken back: %v", err)
	}
	if st, _, _ := f.Library.QuestionState(ctx, f.a, ask.QuestionID); st.Status != librarydomain.QuestionOpen {
		t.Fatalf("open again: %+v", st)
	}
}

// A note taken back before pick-up is gone from the inbox; nothing reopens.
func TestTakeBackANote(t *testing.T) {
	f := setup(t)
	show, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Task", RetryID: "r1", Attachments: []library.AttachmentInput{f.progress(t)}})
	note, _ := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyNote, Text: "typo"})
	if err := f.Library.TakeBack(ctx, f.owner, note.ReplyID); err != nil {
		t.Fatal(err)
	}
	if resp, _ := f.Library.Responses(ctx, f.a); len(resp.Items) != 0 {
		t.Fatalf("%+v", resp.Items)
	}
	evs, _ := f.Store.Events().ListEvents(ctx, f.owner, 0, 100)
	if last := evs[len(evs)-1]; last.Kind != eventlogdomain.EventReplyTakenBack || last.RefID != note.ReplyID {
		t.Fatalf("the change is in the log: %+v", last)
	}
}
