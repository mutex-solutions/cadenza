package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// askAnswered asks a question with two choices and answers it "yes"; the
// agent picks the answer up when pickUp is set.
func askAnswered(t *testing.T, f *fixture, pickUp bool) (library.AskOutput, string) {
	t.Helper()
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{Title: "Task", Text: "Postgres?", Choices: []string{"yes", "no"}, RetryID: "q1"})
	mustOK(t, err)
	ans, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "yes"})
	mustOK(t, err)
	if pickUp {
		mustOK(t, f.Library.AckReplies(ctx, f.a, 0, []string{ans.ReplyID}))
	}
	return ask, ans.ReplyID
}

// reviewed posts version 1 for review and answers it with verdict, which the
// agent picks up.
func reviewed(t *testing.T, f *fixture, verdict string) library.ShowOutput {
	t.Helper()
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.progress(t)}})
	mustOK(t, err)
	ans, err := f.Library.Answer(ctx, f.owner, out.QuestionID, library.AnswerInput{Verdict: verdict, PostID: out.PostID})
	mustOK(t, err)
	mustOK(t, f.Library.AckReplies(ctx, f.a, 0, []string{ans.ReplyID}))
	return out
}

func threadStatus(t *testing.T, f *fixture, id string) string {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, id)
	mustOK(t, err)
	return v.Thread.Status
}

// A correction reaches the same session, in its inbox and through wait,
// marked as one; the question stays answered.
func TestCorrectionReachesTheAgent(t *testing.T) {
	f := setup(t)
	ask, _ := askAnswered(t, f, true)
	fix, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "no", Text: "too heavy", Again: true})
	mustOK(t, err)
	st, _, err := f.Library.QuestionState(ctx, f.a, ask.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionAnswered || st.Answer.ID != fix.ReplyID || !st.Answer.Correction || st.Answer.Choice != "no" {
		t.Fatalf("wait gives the correction: %+v %v", st, err)
	}
	resp, err := f.Library.Responses(ctx, f.a)
	if err != nil || len(resp.Items) != 1 || resp.Items[0].ID != fix.ReplyID || !resp.Items[0].Correction {
		t.Fatalf("the inbox gives the correction alone: %+v %v", resp.Items, err)
	}
	if !strings.HasPrefix(resp.NextStep, "The owner corrected an answer you already had.") || !strings.Contains(resp.NextStep, "1 answer") {
		t.Fatalf("the next step says so: %q", resp.NextStep)
	}
}

// The app gets both answers, the second marked, and a correction can be
// corrected once the agent has it.
func TestCorrectionInTheApp(t *testing.T) {
	f := setup(t)
	ask, _ := askAnswered(t, f, true)
	fix, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "no", Again: true})
	mustOK(t, err)
	v, err := f.Library.ThreadView(ctx, f.owner, ask.ThreadID)
	mustOK(t, err)
	if len(v.Replies) != 2 || v.Replies[0].Correction || !v.Replies[1].Correction || v.Thread.Open != 0 {
		t.Fatalf("both answers, the second marked: %+v", v)
	}
	mustOK(t, f.Library.AckReplies(ctx, f.a, 0, []string{fix.ReplyID}))
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "yes", Again: true}); err != nil {
		t.Fatalf("a correction can be corrected: %v", err)
	}
}

// A second answer needs again, an answer the agent has, and the rules of the
// first answer.
func TestCorrectionRefused(t *testing.T) {
	f := setup(t)
	ask, first := askAnswered(t, f, false)
	again := library.AnswerInput{Choice: "no", Again: true}
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, again); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("before the agent has the first answer: %v", err)
	}
	mustOK(t, f.Library.AckReplies(ctx, f.a, 0, []string{first}))
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "no"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an older app's second answer is refused as before: %v", err)
	}
	for _, in := range []library.AnswerInput{{Again: true}, {Again: true, Choice: "maybe"}, {Again: true, Verdict: librarydomain.VerdictApprove}} {
		if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, in); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%+v: %v", in, err)
		}
	}
	if _, err := f.Library.Answer(ctx, "o_other", ask.QuestionID, again); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("another account: %v", err)
	}
	open, err := f.Library.Ask(ctx, f.a, library.AskInput{Title: "Other", Text: "Redis?", RetryID: "q2"})
	mustOK(t, err)
	if _, err := f.Library.Answer(ctx, f.owner, open.QuestionID, library.AnswerInput{Text: "no", Again: true}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an open question has nothing to correct: %v", err)
	}
	mustOK(t, f.Library.Dismiss(ctx, f.owner, open.QuestionID))
	if _, err := f.Library.Answer(ctx, f.owner, open.QuestionID, library.AnswerInput{Text: "no", Again: true}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a dismissed question: %v", err)
	}
}

// Once another session continued the work, a correction would reach an agent
// that never got the first answer: it is refused, and nobody gets it.
func TestCorrectionNeverReachesAnotherSession(t *testing.T) {
	f := setup(t)
	ask, _ := askAnswered(t, f, true)
	_, next := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(library.AdoptAfterIdle)
	_, err := f.Library.Show(ctx, next, library.ShowInput{Title: "round 2", ThreadID: ask.ThreadID, RetryID: "r2",
		Attachments: []library.AttachmentInput{f.progress(t)}})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "no", Again: true})
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "another agent session") {
		t.Fatalf("want a refusal that says why: %v", err)
	}
	for _, a := range []library.Actor{f.a, next} {
		if resp, err := f.Library.Responses(ctx, a); err != nil || len(resp.Items) != 0 {
			t.Fatalf("%s got %+v %v", a.SessionID, resp.Items, err)
		}
	}
}

// Taking a correction back leaves the first answer, which the agent has.
func TestTakeBackACorrection(t *testing.T) {
	f := setup(t)
	ask, first := askAnswered(t, f, true)
	fix, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Choice: "no", Again: true})
	mustOK(t, err)
	mustOK(t, f.Library.TakeBack(ctx, f.owner, fix.ReplyID))
	st, _, err := f.Library.QuestionState(ctx, f.a, ask.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionAnswered || st.Answer.ID != first || st.Answer.Correction {
		t.Fatalf("the first answer stands: %+v %v", st, err)
	}
	if resp, _ := f.Library.Responses(ctx, f.a); len(resp.Items) != 0 {
		t.Fatalf("nothing new for the agent: %+v", resp.Items)
	}
}

// A corrected verdict changes the artifact's status, and taking it back
// brings the first verdict's status back.
func TestCorrectedVerdictSetsTheStatus(t *testing.T) {
	f := setup(t)
	out := reviewed(t, f, librarydomain.VerdictApprove)
	fix, err := f.Library.Answer(ctx, f.owner, out.QuestionID,
		library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "bigger", Again: true})
	mustOK(t, err)
	if s := threadStatus(t, f, out.ThreadID); s != librarydomain.ThreadChangesRequested {
		t.Fatalf("after the correction: %s", s)
	}
	mustOK(t, f.Library.TakeBack(ctx, f.owner, fix.ReplyID))
	if s := threadStatus(t, f, out.ThreadID); s != librarydomain.ThreadApproved {
		t.Fatalf("after taking it back: %s", s)
	}
}

// A verdict covers only the version it was given on: once a newer one
// arrived, neither a correction nor taking one back can approve it.
func TestCorrectedVerdictNeverApprovesANewerVersion(t *testing.T) {
	f := setup(t)
	out := reviewed(t, f, librarydomain.VerdictApprove)
	fix, err := f.Library.Answer(ctx, f.owner, out.QuestionID,
		library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "bigger", Again: true})
	mustOK(t, err)
	next, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout 2", ThreadID: out.ThreadID, RetryID: "r2", Review: true,
		Attachments: []library.AttachmentInput{f.progress(t)}})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, next.QuestionID, library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "still"})
	mustOK(t, err)
	mustOK(t, f.Library.TakeBack(ctx, f.owner, fix.ReplyID))
	if s := threadStatus(t, f, out.ThreadID); s != librarydomain.ThreadChangesRequested {
		t.Fatalf("the first version's OK came back on the second: %s", s)
	}
	for _, post := range []string{"", out.PostID, next.PostID} {
		_, err := f.Library.Answer(ctx, f.owner, out.QuestionID, library.AnswerInput{Verdict: librarydomain.VerdictApprove, PostID: post, Again: true})
		if !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("approving the old review with post %q: %v", post, err)
		}
	}
	if s := threadStatus(t, f, out.ThreadID); s != librarydomain.ThreadChangesRequested {
		t.Fatalf("status %s", s)
	}
}

// Asking for changes can point at a part of the version reviewed, which
// reaches the agent and the apps.
func TestRequestChangesPointsAtABlock(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true, Attachments: []library.AttachmentInput{f.progress(t)}})
	mustOK(t, err)
	spot := &library.Spot{Block: "summary"}
	refused := []library.AnswerInput{
		{Verdict: librarydomain.VerdictRequestChanges, Text: "x", Spot: &library.Spot{Attachment: 1}},
		{Verdict: librarydomain.VerdictRequestChanges, Text: "x", Spot: &library.Spot{Attachment: -1}},
		{Verdict: librarydomain.VerdictApprove, Spot: spot},
	}
	for _, in := range refused {
		if _, err := f.Library.Answer(ctx, f.owner, out.QuestionID, in); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%+v: %v", in, err)
		}
	}
	other, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Other", NewThread: true, RetryID: "r2", Attachments: []library.AttachmentInput{f.progress(t)}})
	mustOK(t, err)
	in := library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "shorter", Spot: spot, PostID: other.PostID}
	if _, err := f.Library.Answer(ctx, f.owner, out.QuestionID, in); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("another artifact's version: %v", err)
	}
	in.PostID = out.PostID
	_, err = f.Library.Answer(ctx, f.owner, out.QuestionID, in)
	mustOK(t, err)
	st, _, err := f.Library.QuestionState(ctx, f.a, out.QuestionID)
	if err != nil || st.Answer.Spot == nil || *st.Answer.Spot != *spot || st.Answer.PostID != out.PostID {
		t.Fatalf("the agent gets the spot: %+v %v", st.Answer, err)
	}
	v, err := f.Library.ThreadView(ctx, f.owner, out.ThreadID)
	if err != nil || len(v.Replies) != 1 || v.Replies[0].Spot == nil || v.Replies[0].Spot.Block != "summary" {
		t.Fatalf("the app gets the spot: %+v %v", v.Replies, err)
	}
}
