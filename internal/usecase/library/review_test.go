package library_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (f *fixture) progress(t *testing.T) library.AttachmentInput {
	t.Helper()
	return library.AttachmentInput{Template: "progress", Data: json.RawMessage(`{"summary":"halfway"}`)}
}

// post --review asks for the owner's OK with a review question, answered
// with a verdict that reaches the agent (R32).
func TestPostReviewAsksForTheOwnersOK(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true, Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil || out.QuestionID == "" {
		t.Fatalf("post --review: %+v %v", out, err)
	}
	if again, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.progress(t)}}); again.QuestionID != out.QuestionID {
		t.Fatal("a retry returns the same review")
	}
	v, _ := f.Library.ThreadView(ctx, f.owner, out.ThreadID)
	if len(v.Questions) != 1 || !v.Questions[0].Review || v.Questions[0].PostID != out.PostID || !strings.Contains(v.Questions[0].TextHTML, library.ReviewQuestion) {
		t.Fatalf("the app gets a review card: %+v", v.Questions)
	}
	for _, wrong := range []library.AnswerInput{{Choice: "yes"}, {Text: "ok"}} {
		if _, err := f.Library.Answer(ctx, f.owner, out.QuestionID, wrong); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("a review takes a verdict, not %+v: %v", wrong, err)
		}
	}
}

// The verdict on a review reaches the agent and reads as changes requested.
func TestReviewVerdictReachesTheAgent(t *testing.T) {
	f := setup(t)
	out, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true, Attachments: []library.AttachmentInput{f.progress(t)}})
	if _, err := f.Library.Answer(ctx, f.owner, out.QuestionID, library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "bigger"}); err != nil {
		t.Fatal(err)
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, out.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionAnswered || st.Answer.Verdict != librarydomain.VerdictRequestChanges || st.Answer.Text != "bigger" {
		t.Fatalf("the agent gets the verdict: %+v %v", st, err)
	}
	if step := library.NextStep([]library.Response{*st.Answer}); !strings.HasPrefix(step, "Changes requested") {
		t.Fatalf("a review asking for changes reads as changes requested: %q", step)
	}
}

// Your OK on a review makes the thread approved (the library's Approved
// filter); taking it back before the agent sees it makes it active again.
func TestReviewVerdictSetsTheThreadStatus(t *testing.T) {
	f := setup(t)
	out, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true, Attachments: []library.AttachmentInput{f.progress(t)}})
	ans, err := f.Library.Answer(ctx, f.owner, out.QuestionID, library.AnswerInput{Verdict: librarydomain.VerdictApprove})
	if err != nil {
		t.Fatal(err)
	}
	status := func() string {
		v, err := f.Library.ThreadView(ctx, f.owner, out.ThreadID)
		if err != nil {
			t.Fatal(err)
		}
		return v.Thread.Status
	}
	if s := status(); s != librarydomain.ThreadApproved {
		t.Fatalf("approving the review approves the thread: %s", s)
	}
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); err != nil {
		t.Fatal(err)
	}
	if s := status(); s != librarydomain.ThreadActive {
		t.Fatalf("taking the OK back makes the thread active again: %s", s)
	}
}

func TestAskReviewAndItsLimits(t *testing.T) {
	f := setup(t)
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Ship it?", Review: true, RetryID: "q1", Title: "Release"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Verdict: librarydomain.VerdictApprove}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Ship it?", Review: true, Choices: []string{"yes"}, RetryID: "q2"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a review with choices: %v", err)
	}
	plain, _ := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Postgres?", RetryID: "q3"})
	if _, err := f.Library.Answer(ctx, f.owner, plain.QuestionID, library.AnswerInput{Verdict: librarydomain.VerdictApprove}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a verdict on a plain question: %v", err)
	}
	opts := library.AttachmentInput{Template: "options", Data: json.RawMessage(`{"question":"Which?","options":[{"title":"A","text":"a"},{"title":"B","text":"b"}]}`)}
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Pick", RetryID: "r9", Review: true, Attachments: []library.AttachmentInput{opts}}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a post that asks already can't ask for review too: %v", err)
	}
}

// The plan template asks for review by default.
func TestPlanTemplateAsksForReview(t *testing.T) {
	f := setup(t)
	plan := library.AttachmentInput{Template: "plan", Data: json.RawMessage(`{"goal":"GitHub sign-in","steps":[{"text":"OAuth app","done":false}]}`)}
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{plan}})
	if err != nil || out.QuestionID == "" {
		t.Fatalf("plan: %+v %v", out, err)
	}
	plain, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Progress", RetryID: "r2", Attachments: []library.AttachmentInput{f.progress(t)}})
	if plain.QuestionID != "" {
		t.Fatal("other templates ask nothing")
	}
}
