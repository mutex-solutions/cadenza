package library_test

import (
	"encoding/json"
	"strings"
	"sync"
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

// A verdict for an older round is rejected once the agent posts a newer round,
// so stale approvals can't mark unseen work approved.
func TestReviewVerdictRejectsAnOlderRound(t *testing.T) {
	f := setup(t)
	first, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: first.ThreadID, Title: "Checkout v2", RetryID: "r2", Review: true,
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []library.AnswerInput{
		{Verdict: librarydomain.VerdictApprove},
		{Verdict: librarydomain.VerdictRequestChanges, Text: "still bigger", PostID: first.PostID},
		{Verdict: librarydomain.VerdictApprove, PostID: second.PostID},
	} {
		if _, err := f.Library.Answer(ctx, f.owner, first.QuestionID, in); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("stale review verdict %+v: want conflict, got %v", in, err)
		}
	}
	if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: first.PostID, Kind: librarydomain.ReplyVerdict,
		Verdict: librarydomain.VerdictApprove}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("stale add-reply verdict: want conflict, got %v", err)
	}
	v, err := f.Library.ThreadView(ctx, f.owner, first.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Thread.Status != librarydomain.ThreadActive {
		t.Fatalf("stale verdict changed the thread status: %s", v.Thread.Status)
	}
	if _, err := f.Library.Answer(ctx, f.owner, second.QuestionID, library.AnswerInput{
		Verdict: librarydomain.VerdictApprove, PostID: second.PostID}); err != nil {
		t.Fatalf("verdict on the latest round: %v", err)
	}
	v, _ = f.Library.ThreadView(ctx, f.owner, first.ThreadID)
	if v.Thread.Status != librarydomain.ThreadApproved {
		t.Fatalf("approving the latest round approves the thread: %s", v.Thread.Status)
	}
}

// Racing a new round against an approval never leaves the thread approved for
// unseen work: either the approval conflicts, or the new round reopens it.
func TestConcurrentRoundAndReviewVerdictNeverApprovesUnseenWork(t *testing.T) {
	for range 8 {
		f := setup(t)
		first, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true,
			Attachments: []library.AttachmentInput{f.progress(t)}})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var answerErr, showErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, answerErr = f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{
				Verdict: librarydomain.VerdictApprove, PostID: first.PostID})
		}()
		go func() {
			defer wg.Done()
			<-start
			_, showErr = f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: first.ThreadID, Title: "Checkout v2",
				RetryID: "r2", Attachments: []library.AttachmentInput{f.progress(t)}})
		}()
		close(start)
		wg.Wait()
		if showErr != nil {
			t.Fatalf("new round failed: %v", showErr)
		}
		if answerErr != nil && !kernel.Is(answerErr, kernel.KindConflict) {
			t.Fatalf("unexpected approval error: %v", answerErr)
		}
		v, err := f.Library.ThreadView(ctx, f.owner, first.ThreadID)
		if err != nil {
			t.Fatal(err)
		}
		if len(v.Posts) != 2 {
			t.Fatalf("wanted two rounds, got %d", len(v.Posts))
		}
		if v.Thread.Status != librarydomain.ThreadActive {
			t.Fatalf("a racing approval left unseen work %s", v.Thread.Status)
		}
	}
}

// answerReviewConcurrently sends approve and request_changes at the same
// moment from two goroutines, like two devices answering one review.
func answerReviewConcurrently(f *fixture, questionID, postID string) (approveErr, changesErr error) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, approveErr = f.Library.Answer(ctx, f.owner, questionID, library.AnswerInput{
			Verdict: librarydomain.VerdictApprove, PostID: postID})
	}()
	go func() {
		defer wg.Done()
		<-start
		_, changesErr = f.Library.Answer(ctx, f.owner, questionID, library.AnswerInput{
			Verdict: librarydomain.VerdictRequestChanges, Text: "not yet", PostID: postID})
	}()
	close(start)
	wg.Wait()
	return approveErr, changesErr
}

// reviewWinner checks exactly one answer won, the loser got a conflict, and
// returns the winning verdict.
func reviewWinner(t *testing.T, approveErr, changesErr error) string {
	t.Helper()
	if approveErr == nil && changesErr == nil {
		t.Fatal("both review answers succeeded")
	}
	if approveErr != nil && changesErr != nil {
		t.Fatal("neither review answer succeeded")
	}
	winner, loserErr, verdict := approveErr, changesErr, librarydomain.VerdictApprove
	if approveErr != nil {
		winner, loserErr, verdict = changesErr, approveErr, librarydomain.VerdictRequestChanges
	}
	if winner != nil || !kernel.Is(loserErr, kernel.KindConflict) {
		t.Fatalf("loser error %v (winner %v)", loserErr, winner)
	}
	return verdict
}

func checkReviewAnswer(t *testing.T, f *fixture, threadID, wantVerdict string) {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, threadID)
	if err != nil {
		t.Fatal(err)
	}
	wantStatus := librarydomain.ThreadApproved
	if wantVerdict == librarydomain.VerdictRequestChanges {
		wantStatus = librarydomain.ThreadChangesRequested
	}
	if v.Thread.Status != wantStatus {
		t.Fatalf("thread status %q, want %q", v.Thread.Status, wantStatus)
	}
	answers := 0
	for _, r := range v.Replies {
		if r.Kind != librarydomain.ReplyAnswer {
			continue
		}
		answers++
		if r.Verdict != wantVerdict {
			t.Fatalf("stored verdict %q, want %q", r.Verdict, wantVerdict)
		}
	}
	if answers != 1 {
		t.Fatalf("got %d answer replies, want 1", answers)
	}
}

// Two devices answering the same review with opposite verdicts: exactly one
// answer is accepted and the other gets a conflict, never an overwrite.
func TestConcurrentReviewAnswersOnlyOneWins(t *testing.T) {
	for range 8 {
		f := setup(t)
		out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true,
			Attachments: []library.AttachmentInput{f.progress(t)}})
		if err != nil {
			t.Fatal(err)
		}
		approveErr, changesErr := answerReviewConcurrently(f, out.QuestionID, out.PostID)
		want := reviewWinner(t, approveErr, changesErr)
		checkReviewAnswer(t, f, out.ThreadID, want)
	}
}

// Approving through the thread status also rejects an older round when the
// caller names it, and accepts the latest round (or an omitted post id).
func TestThreadStatusApprovalChecksRound(t *testing.T) {
	f := setup(t)
	first, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: first.ThreadID, Title: "Checkout v2", RetryID: "r2",
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Library.SetThreadStatus(ctx, f.owner, first.ThreadID, library.ThreadStatusInput{
		Status: librarydomain.ThreadApproved, PostID: first.PostID}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("approving an older round by status: want conflict, got %v", err)
	}
	if err := f.Library.SetThreadStatus(ctx, f.owner, first.ThreadID, library.ThreadStatusInput{
		Status: librarydomain.ThreadApproved, PostID: second.PostID}); err != nil {
		t.Fatalf("approving the latest round by status: %v", err)
	}
	if err := f.Library.SetThreadStatus(ctx, f.owner, first.ThreadID, library.ThreadStatusInput{
		Status: librarydomain.ThreadActive}); err != nil {
		t.Fatalf("reopening: %v", err)
	}
	if err := f.Library.SetThreadStatus(ctx, f.owner, first.ThreadID, library.ThreadStatusInput{
		Status: librarydomain.ThreadApproved}); err != nil {
		t.Fatalf("approving without a post id: %v", err)
	}
}
