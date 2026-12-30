package library_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (f *fixture) progress(t *testing.T) library.AttachmentInput {
	t.Helper()
	return library.AttachmentInput{Template: "progress", Data: json.RawMessage(`{"summary":"halfway"}`)}
}

// post --review asks for the owner's OK with a review question, answered
// with a verdict that reaches the agent.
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
	if len(v.Questions) != 1 || !v.Questions[0].Review || v.Questions[0].PostID != out.PostID || !strings.Contains(v.Questions[0].TextHTML, "Approve “Checkout” (version 1)?") {
		t.Fatalf("the app gets a review card: %+v", v.Questions)
	}
	for _, wrong := range []library.AnswerInput{{Choice: "yes"}, {Text: "ok"}} {
		if _, err := f.Library.Answer(ctx, f.owner, out.QuestionID, wrong); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("a review takes a verdict, not %+v: %v", wrong, err)
		}
	}
}

// A review names the version as the tabs count it: a question between two
// versions has no number, so it takes none.
func TestReviewNamesTheVersionOfTheTabs(t *testing.T) {
	f := setup(t)
	n := &reads{}
	s := f.libraryOn(wholeReads{f.Store.Library(), n})
	post := func(retry, thread string) library.ShowOutput {
		t.Helper()
		out, err := s.Show(ctx, f.a, library.ShowInput{Title: "Checkout", ThreadID: thread, RetryID: retry, Review: true,
			Attachments: []library.AttachmentInput{f.progress(t)}})
		mustOK(t, err)
		return out
	}
	first := post("r1", "")
	_, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: first.ThreadID, Text: "Which?", Why: "Two ways", Choices: []string{"a", "b"},
		RetryID: "q1", RequireContext: true})
	mustOK(t, err)
	second := post("r2", first.ThreadID)
	if n.all != 0 {
		t.Errorf("asking for review read the whole artifact %d times", n.all)
	}
	if q := questionView(t, f, first.ThreadID, second.QuestionID); !strings.Contains(q.TextHTML, "“Checkout” (version 2)?") {
		t.Fatalf("the card says %s, the tab Version 2", q.TextHTML)
	}
}

// A question about a post keeps the reasons given with it: they show under it.
func TestAskAboutAPostKeepsItsReasons(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{f.progress(t)}})
	mustOK(t, err)
	in := library.AskInput{PostID: out.PostID, Text: "Ship it?", Why: "Tests pass", IfYes: "I deploy", IfNo: "I wait", RetryID: "q1", RequireContext: true}
	asked, err := f.Library.Ask(ctx, f.a, in)
	mustOK(t, err)
	v := f.thread(t, out.ThreadID)
	if len(v.Posts) != 1 || len(v.Questions) != 1 || v.Questions[0].ID != asked.QuestionID {
		t.Fatalf("one question on the post, no version of its own: %+v", v)
	}
	for _, want := range []string{"Ship it?", "Why", "Tests pass", "If yes", "I deploy", "If no", "I wait"} {
		if !strings.Contains(v.Questions[0].TextHTML, want) {
			t.Errorf("the card lacks %q: %s", want, v.Questions[0].TextHTML)
		}
	}
	in.RetryID, in.Why = "q2", strings.Repeat("x", library.MaxQuestion)
	if _, err := f.Library.Ask(ctx, f.a, in); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("reasons too long to show are refused, not cut: %v", err)
	}
}

// Markdown left open in one part of the question, such as a code block, ends
// with that part: the owner still reads what happens on yes and on no.
func TestAnUnclosedCodeBlockKeepsTheOtherReasons(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Parser", RetryID: "r1", Attachments: []library.AttachmentInput{f.progress(t)}})
	mustOK(t, err)
	asked, err := f.Library.Ask(ctx, f.a, library.AskInput{PostID: out.PostID, Text: "Merge it?\n\n```\ndiff", Why: "The log:\n\n```\npanic: nil map",
		IfYes: "I merge", IfNo: "I wait", RetryID: "q1"})
	mustOK(t, err)
	// The test's renderer makes one paragraph of each text it gets.
	got := questionView(t, f, out.ThreadID, asked.QuestionID).TextHTML
	for _, own := range []string{"<p>Merge it?", "<p>**Why:** The log:", "<p>**If yes:** I merge</p>", "<p>**If no:** I wait</p>"} {
		if !strings.Contains(got, own) {
			t.Errorf("%q is not rendered on its own: %s", own, got)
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

// showRound posts another round with or without a review question.
func showRound(t *testing.T, f *fixture, threadID, retryID string, review bool) library.ShowOutput {
	t.Helper()
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: threadID, Title: "Round " + retryID, RetryID: retryID,
		Review: review, Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// questionView finds one question in a thread's owner view.
func questionView(t *testing.T, f *fixture, threadID, questionID string) library.QuestionView {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, threadID)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range v.Questions {
		if q.ID == questionID {
			return q
		}
	}
	t.Fatalf("question %s not in thread %s", questionID, threadID)
	return library.QuestionView{}
}

// sawEvent reports whether the subscription received a matching change.
func sawEvent(sub *eventlog.Subscription, kind, threadID, refID string) bool {
	for {
		select {
		case e := <-sub.C:
			if e.Kind == kind && e.ThreadID == threadID && e.RefID == refID {
				return true
			}
		default:
			return false
		}
	}
}

// A new review round replaces the earlier open review, points it at the new
// review, and tells live clients the question changed.
func TestNewRoundClosesEarlierReviewQuestion(t *testing.T) {
	f := setup(t)
	first := showRound(t, f, "", "r1", true)
	sub := f.Bus.Subscribe(20)
	defer sub.Close()
	second := showRound(t, f, first.ThreadID, "r2", true)
	old := questionView(t, f, first.ThreadID, first.QuestionID)
	if old.Status != librarydomain.QuestionReplaced || old.ReplacedBy != second.QuestionID {
		t.Fatalf("earlier review %+v, want replaced by %s", old, second.QuestionID)
	}
	fresh := questionView(t, f, first.ThreadID, second.QuestionID)
	if fresh.Status != librarydomain.QuestionOpen || !fresh.Review {
		t.Fatalf("new review %+v", fresh)
	}
	if !sawEvent(sub, eventlogdomain.EventQuestionChanged, first.ThreadID, first.QuestionID) {
		t.Fatal("no question.changed event for the earlier review")
	}
	if _, err := f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{
		Verdict: librarydomain.VerdictApprove}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answering the replaced review: want conflict, got %v", err)
	}
}

// A new round without a review replaces the earlier review with the new
// round instead of leaving it open forever; live clients get question.changed.
func TestRoundWithoutReviewSupersedesEarlierReviewQuestion(t *testing.T) {
	f := setup(t)
	first := showRound(t, f, "", "r1", true)
	sub := f.Bus.Subscribe(20)
	defer sub.Close()
	second := showRound(t, f, first.ThreadID, "r2", false)
	if second.QuestionID != "" {
		t.Fatalf("a round without review asked a question: %s", second.QuestionID)
	}
	old := questionView(t, f, first.ThreadID, first.QuestionID)
	if old.Status != librarydomain.QuestionReplaced || old.ReplacedBy != second.PostID {
		t.Fatalf("earlier review %+v, want replaced by post %s", old, second.PostID)
	}
	if !sawEvent(sub, eventlogdomain.EventQuestionChanged, first.ThreadID, first.QuestionID) {
		t.Fatal("no question.changed event for the superseded review")
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, first.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionReplaced || st.ReplacedBy != second.PostID {
		t.Fatalf("waiting agent sees the review replaced by the new round: %+v %v", st, err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{
		Verdict: librarydomain.VerdictApprove}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answering the superseded review: want conflict, got %v", err)
	}
}

// A post-less ask --review is also closed by the next round.
func TestPostlessAskReviewClosedByNewRound(t *testing.T) {
	f := setup(t)
	post := showRound(t, f, "", "r1", false)
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: post.ThreadID, Text: "Ship it?", Review: true, RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	if q := questionView(t, f, post.ThreadID, ask.QuestionID); q.PostID != "" || !q.Review {
		t.Fatalf("post-less review %+v", q)
	}
	sub := f.Bus.Subscribe(20)
	defer sub.Close()
	next := showRound(t, f, post.ThreadID, "r2", false)
	old := questionView(t, f, post.ThreadID, ask.QuestionID)
	if old.Status != librarydomain.QuestionReplaced || old.ReplacedBy != next.PostID {
		t.Fatalf("post-less review %+v, want replaced by post %s", old, next.PostID)
	}
	if !sawEvent(sub, eventlogdomain.EventQuestionChanged, post.ThreadID, ask.QuestionID) {
		t.Fatal("no question.changed event for the post-less review")
	}
}

// Asking another review replaces the earlier open one, so a thread has one
// answerable review card rather than duplicates.
func TestAskReviewReplacesEarlierOpenReview(t *testing.T) {
	f := setup(t)
	post := showRound(t, f, "", "r1", false)
	first, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: post.ThreadID, PostID: post.PostID,
		Text: "Ship it?", Review: true, RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	sub := f.Bus.Subscribe(20)
	defer sub.Close()
	second, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: post.ThreadID, PostID: post.PostID,
		Text: "Ship it now?", Review: true, RetryID: "q2"})
	if err != nil {
		t.Fatal(err)
	}
	old := questionView(t, f, post.ThreadID, first.QuestionID)
	if old.Status != librarydomain.QuestionReplaced || old.ReplacedBy != second.QuestionID {
		t.Fatalf("first review %+v, want replaced by %s", old, second.QuestionID)
	}
	fresh := questionView(t, f, post.ThreadID, second.QuestionID)
	if fresh.Status != librarydomain.QuestionOpen || !fresh.Review {
		t.Fatalf("second review %+v", fresh)
	}
	if !sawEvent(sub, eventlogdomain.EventQuestionChanged, post.ThreadID, first.QuestionID) {
		t.Fatal("no question.changed event for the replaced review")
	}
}

// ask --review for an older round is rejected up front with a conflict and
// a fix; the latest round is accepted.
func TestAskReviewRejectsOlderRound(t *testing.T) {
	f := setup(t)
	first := showRound(t, f, "", "r1", false)
	second := showRound(t, f, first.ThreadID, "r2", false)
	_, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: first.ThreadID, PostID: first.PostID, Text: "Ship it?",
		Review: true, RetryID: "q1"})
	var ke *kernel.Error
	if !kernel.Is(err, kernel.KindConflict) || !errors.As(err, &ke) || ke.Fix != "ask on the latest post" {
		t.Fatalf("ask review on older round: %v", err)
	}
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: first.ThreadID, PostID: second.PostID, Text: "Ship it?",
		Review: true, RetryID: "q2"})
	if err != nil || ask.QuestionID == "" {
		t.Fatalf("ask review on latest round: %+v %v", ask, err)
	}
}

// serviceWithStore builds the library service over a wrapped store, for
// tests that make a storage read return stale or counting state.
func serviceWithStore(f *fixture, store library.Store) *library.Service {
	return library.NewService(library.Deps{Store: store, Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
}

// staleCountStore makes unlocked thread reads show no open questions, as if
// another transaction's ask --review committed after the read.
type staleCountStore struct {
	library.Store
}

func (s staleCountStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(staleCountRepo{Repo: r}) })
}

type staleCountRepo struct {
	library.Repo
}

func (r staleCountRepo) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	t, err := r.Repo.GetThread(ctx, owner, id)
	if err == nil && t != nil {
		t.OpenQuestions = 0
	}
	return t, err
}

// A new round uses the locked thread read, so an unlocked read's stale
// open-question count cannot make it skip closing an open review.
func TestNewRoundUsesLockedThreadReadForOpenReviews(t *testing.T) {
	f := setup(t)
	first := showRound(t, f, "", "r1", true)
	svc := serviceWithStore(f, staleCountStore{f.Store.Library()})
	second, err := svc.Show(ctx, f.a, library.ShowInput{ThreadID: first.ThreadID, Title: "Round r2", RetryID: "r2",
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	old := questionView(t, f, first.ThreadID, first.QuestionID)
	if old.Status != librarydomain.QuestionReplaced || old.ReplacedBy != second.PostID || second.QuestionID != "" {
		t.Fatalf("review left open after new round: %+v (second %+v)", old, second)
	}
}

// countingReviewsStore records how often ListOpenReviews runs.
type countingReviewsStore struct {
	library.Store
	calls *int
}

func (s countingReviewsStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(countingReviewsRepo{Repo: r, calls: s.calls}) })
}

type countingReviewsRepo struct {
	library.Repo
	calls *int
}

func (r countingReviewsRepo) ListOpenReviews(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Question, error) {
	(*r.calls)++
	return r.Repo.ListOpenReviews(ctx, owner, threadID)
}

// With no open questions on the thread, a post skips listing open reviews
// while still creating its own review question.
func TestNewRoundWithNoOpenQuestionsSkipsReviewLookup(t *testing.T) {
	f := setup(t)
	first := showRound(t, f, "", "r1", false)
	calls := 0
	svc := serviceWithStore(f, countingReviewsStore{Store: f.Store.Library(), calls: &calls})
	second, err := svc.Show(ctx, f.a, library.ShowInput{ThreadID: first.ThreadID, Title: "Round r2", RetryID: "r2", Review: true,
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil || second.QuestionID == "" {
		t.Fatalf("review post: %+v %v", second, err)
	}
	if calls != 0 {
		t.Fatalf("ListOpenReviews called %d times with no open questions", calls)
	}
	q := questionView(t, f, first.ThreadID, second.QuestionID)
	if q.Status != librarydomain.QuestionOpen || !q.Review {
		t.Fatalf("new review %+v", q)
	}
}

// Approving through the thread status requires the latest round's post id
// and rejects an older round.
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
		Status: librarydomain.ThreadApproved}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("approving without a post id: want invalid, got %v", err)
	}
}

// Answering a post-less review with the round's post records that post on
// the reply instead of leaving it empty.
func TestPostlessReviewAnswerRecordsReviewedPost(t *testing.T) {
	f := setup(t)
	post := showRound(t, f, "", "r1", false)
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: post.ThreadID, Text: "Ship it?", Review: true, RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	ans, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{
		Verdict: librarydomain.VerdictApprove, PostID: post.PostID})
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.Library.ThreadView(ctx, f.owner, post.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range v.Replies {
		if r.ID == ans.ReplyID {
			found = true
			if r.PostID != post.PostID {
				t.Fatalf("reply post %q, want %q", r.PostID, post.PostID)
			}
		}
	}
	if !found {
		t.Fatalf("answer reply %s not in thread view", ans.ReplyID)
	}
}
