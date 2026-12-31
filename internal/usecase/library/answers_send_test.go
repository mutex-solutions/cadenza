package library_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// inbox is what the agent's next inbox holds, by question id.
func (f *fixture) inbox(t *testing.T) map[string]library.Response {
	t.Helper()
	resp, err := f.Library.Responses(ctx, f.a)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]library.Response{}
	for _, it := range resp.Items {
		out[it.QuestionID] = it
	}
	return out
}

// A proposal is approved, changed or rejected, each with a note; the agent
// reads the decision and its own key. A plain text answer, as an older app
// sends, is stored as said and decides nothing.
func TestProposalDecisions(t *testing.T) {
	f := setup(t)
	p := func(key string) library.PostQuestion {
		return library.PostQuestion{Key: key, Text: "Rename the step?", Proposal: "Call it **Pay**"}
	}
	out := f.postAsking(t, "r1", []library.PostQuestion{p("a"), p("b"), p("c"), p("d"), p("e")})
	q := out.QuestionIDs
	answers := []library.AnswerInput{
		{Decision: librarydomain.DecisionApprove, Note: "Good"},
		{Decision: librarydomain.DecisionChange, Text: "Call it Checkout", Note: "Same word as the page"},
		{Decision: librarydomain.DecisionReject, Text: "Not now"}, // an app that sends the remark as text
		{Text: "Fine by me"},
	}
	for i, in := range answers {
		if _, err := f.Library.Answer(ctx, f.owner, q[i], in); err != nil {
			t.Fatalf("answer %d: %v", i+1, err)
		}
	}
	bad := map[string]library.AnswerInput{
		"a change needs the new wording":      {Decision: librarydomain.DecisionChange, Text: " "},
		`unknown decision "maybe"`:            {Decision: "maybe"},
		"a decision on a proposal takes no":   {Decision: librarydomain.DecisionApprove, Choice: "A"},
		"only a change carries a new wording": {Decision: librarydomain.DecisionApprove, Text: "New words", Note: "Why"},
		"a note goes with a decision":         {Text: "Fine", Note: "Why"},
	}
	for want, in := range bad {
		if _, err := f.Library.Answer(ctx, f.owner, q[4], in); !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), want) {
			t.Errorf("want invalid %q, got %v", want, err)
		}
	}
	got := f.inbox(t)
	want := []library.Response{
		{Decision: "approve", Note: "Good", Key: "a"}, {Decision: "change", Text: "Call it Checkout", Note: "Same word as the page", Key: "b"},
		{Decision: "reject", Note: "Not now", Key: "c"}, {Text: "Fine by me", Key: "d"},
	}
	for i, w := range want {
		g := got[q[i]]
		said := library.Response{Decision: g.Decision, Text: g.Text, Note: g.Note, Key: g.Key, Skipped: g.Skipped}
		if !reflect.DeepEqual(said, w) || g.Kind != librarydomain.ReplyAnswer {
			t.Errorf("answer %d reads %+v, want %+v", i+1, g, w)
		}
	}
	if _, ok := got[q[4]]; ok || len(got) != 4 {
		t.Errorf("the unanswered proposal must not read as decided: %+v", got)
	}
	// A decision is for proposals only.
	ask, _ := f.Library.Ask(ctx, f.a, library.AskInput{PostID: out.PostID, Text: "Which?", Choices: []string{"A", "B"}, RetryID: "q1"})
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Decision: librarydomain.DecisionApprove}); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a decision on a choice question: %v", err)
	}
}

// Skipping answers with nothing said: the agent is told and stops waiting,
// and the owner can still take it back and answer.
func TestSkipQuestion(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(2))
	q := out.QuestionIDs[0]
	if _, err := f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Skip: true, Choice: "A"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a skip with an answer: %v", err)
	}
	ans, err := f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Skip: true})
	if err != nil {
		t.Fatal(err)
	}
	st, _, err := f.Library.QuestionState(ctx, f.a, q)
	if err != nil || st.Status != librarydomain.QuestionAnswered || st.Answer == nil || !st.Answer.Skipped || st.Answer.Choice != "" {
		t.Fatalf("the agent reads %+v %v", st, err)
	}
	v := f.thread(t, out.ThreadID)
	if v.Thread.Open != 1 || len(v.Replies) != 1 || !v.Replies[0].Skipped {
		t.Fatalf("the owner sees %d open, replies %+v", v.Thread.Open, v.Replies)
	}
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); err != nil {
		t.Fatalf("take the skip back: %v", err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Choice: "A"}); err != nil {
		t.Fatalf("answer after all: %v", err)
	}
	// A review is approved, sent back or left open, never skipped.
	rev, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Review me", RetryID: "r2", Review: true, Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if _, err := f.Library.Answer(ctx, f.owner, rev.QuestionID, library.AnswerInput{Skip: true}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("skipping a review: %v", err)
	}
}

func (f *fixture) send(t *testing.T, thread string, in library.SendAnswersInput) library.SendAnswersOutput {
	t.Helper()
	out, err := f.Library.SendAnswers(ctx, f.owner, thread, in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Everything collected goes in one call and one inbox: comments, answers of
// every kind and the verdict. The same send again stores nothing more.
func TestSendAnswersTogether(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(6)})
	if err != nil {
		t.Fatal(err)
	}
	q := out.QuestionIDs
	in := library.SendAnswersInput{SendID: "send-0001",
		Comments: []library.QueuedComment{{PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: "Mind the copy"}},
		Answers: []library.QueuedAnswer{
			{QuestionID: q[0], Choice: "B"},
			{QuestionID: q[1], Decision: librarydomain.DecisionChange, Text: "Shorter still"},
			{QuestionID: q[2], Text: "Later"},
			{QuestionID: q[3], Skip: true},
		},
		Review: &library.QueuedReview{QuestionID: out.QuestionID, Verdict: librarydomain.VerdictRequestChanges, Text: "See my notes"},
	}
	sent := f.send(t, out.ThreadID, in)
	if len(sent.Replies) != 6 || sent.Open != 2 || sent.Replayed || sent.SendID != "send-0001" {
		t.Fatalf("receipt %+v", sent)
	}
	if sent.Replies[0].QuestionID != "" || sent.Replies[1].QuestionID != q[0] || sent.Replies[5].QuestionID != out.QuestionID {
		t.Fatalf("the receipt's order: %+v", sent.Replies)
	}
	resp, err := f.Library.Responses(ctx, f.a)
	if err != nil || len(resp.Items) != 6 {
		t.Fatalf("the agent's one inbox has %d items, want 6: %v", len(resp.Items), err)
	}
	if last := resp.Items[5]; last.Verdict != librarydomain.VerdictRequestChanges || resp.Items[0].Kind != librarydomain.ReplyNote || !resp.Items[4].Skipped {
		t.Fatalf("inbox order: %+v", resp.Items)
	}
	sentOnce(t, f, out, in, sent)
}

// sentOnce: the same send again stores nothing more, and its id can't carry
// another send.
func sentOnce(t *testing.T, f *fixture, out library.ShowOutput, in library.SendAnswersInput, sent library.SendAnswersOutput) {
	t.Helper()
	v := f.thread(t, out.ThreadID)
	for _, r := range v.Replies {
		if r.SendID != "send-0001" {
			t.Fatalf("reply %s is not marked with its send: %+v", r.ID, r)
		}
	}
	again := f.send(t, out.ThreadID, in)
	if !again.Replayed || !reflect.DeepEqual(again.Replies, sent.Replies) {
		t.Fatalf("the retry returned %+v, want the first receipt", again)
	}
	if v := f.thread(t, out.ThreadID); len(v.Replies) != 6 {
		t.Fatalf("the retry stored more: %d replies", len(v.Replies))
	}
	other := in
	other.Answers = []library.QueuedAnswer{{QuestionID: out.QuestionIDs[4], Text: "Different"}}
	other.Comments, other.Review = nil, nil
	if _, err := f.Library.SendAnswers(ctx, f.owner, out.ThreadID, other); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a send id used for other answers: %v", err)
	}
}

// A comment another tab sent already is not stored again, though this tab's
// send is another one; taken back, it stays away. Changed words are a new
// comment, and one without an id, from an older app, is always stored.
func TestQueuedCommentIsStoredOnceOverSends(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(1))
	send := func(sendID, commentID, text string) library.SendAnswersOutput {
		return f.send(t, out.ThreadID, library.SendAnswersInput{SendID: sendID, Comments: []library.QueuedComment{
			{PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: text, SendID: commentID}}})
	}
	stored := func(want int) {
		t.Helper()
		if v := f.thread(t, out.ThreadID); len(v.Replies) != want {
			t.Fatalf("%d comments stored, want %d", len(v.Replies), want)
		}
	}
	first := send("tab-one-1", "comment-1", "Shorter")
	second := send("tab-two-1", "comment-1", "Shorter")
	if second.Replayed || !reflect.DeepEqual(second.Replies, first.Replies) {
		t.Fatalf("the other tab's send returned %+v, want the reply of %+v", second, first)
	}
	stored(1)
	if err := f.Library.TakeBack(ctx, f.owner, first.Replies[0].ReplyID); err != nil {
		t.Fatal(err)
	}
	send("tab-two-2", "comment-1", "Shorter")
	stored(0)
	send("tab-two-3", "comment-1", "Shorter still")
	stored(1)
	send("old-app-1", "", "Shorter still")
	send("old-app-2", "", "Shorter still")
	stored(3)
}

// A retry after a take-back does not answer the question again.
func TestSendRetryAfterTakeBack(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(2))
	in := library.SendAnswersInput{SendID: "send-0002", Answers: []library.QueuedAnswer{{QuestionID: out.QuestionIDs[0], Choice: "A"}}}
	sent := f.send(t, out.ThreadID, in)
	if err := f.Library.TakeBack(ctx, f.owner, sent.Replies[0].ReplyID); err != nil {
		t.Fatal(err)
	}
	// The receipt says what the send did, also about how many were left then.
	if again := f.send(t, out.ThreadID, in); !again.Replayed || again.Open != 1 || !reflect.DeepEqual(again.Replies, sent.Replies) {
		t.Fatalf("retry after take-back: %+v, want the first receipt %+v", again, sent)
	}
	if v := f.thread(t, out.ThreadID); len(v.Replies) != 0 || v.Thread.Open != 2 {
		t.Fatalf("the retry answered again: %d replies, %d open", len(v.Replies), v.Thread.Open)
	}
}

// One item that can't be stored drops the whole send, and says so.
func TestSendAnswersIsAllOrNothing(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(3)})
	if err != nil {
		t.Fatal(err)
	}
	other := f.postAsking(t, "r2", manyQuestions(1))
	q := out.QuestionIDs
	good := library.QueuedAnswer{QuestionID: q[0], Choice: "A"}
	note := []library.QueuedComment{{PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: "Note"}}
	cases := map[string]library.SendAnswersInput{
		"not one of the choices": {SendID: "send-bad-1", Comments: note, Answers: []library.QueuedAnswer{good, {QuestionID: q[2], Choice: "Z"}}},
		"in another artifact":    {SendID: "send-bad-2", Comments: note, Answers: []library.QueuedAnswer{good, {QuestionID: other.QuestionIDs[0], Text: "x"}}},
		"asks for your OK":       {SendID: "send-bad-3", Answers: []library.QueuedAnswer{good, {QuestionID: out.QuestionID, Text: "ok"}}},
		"is not a review":        {SendID: "send-bad-4", Answers: []library.QueuedAnswer{good}, Review: &library.QueuedReview{QuestionID: q[1], Verdict: librarydomain.VerdictApprove}},
		"not found":              {SendID: "send-bad-5", Answers: []library.QueuedAnswer{good, {QuestionID: "q_missing", Text: "x"}}},
	}
	for want, in := range cases {
		_, err := f.Library.SendAnswers(ctx, f.owner, out.ThreadID, in)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "nothing was sent") {
			t.Errorf("%s: got %v", want, err)
		}
	}
	shape := map[string]library.SendAnswersInput{
		"send_id must be":    {SendID: "short", Answers: []library.QueuedAnswer{good}},
		"nothing to send":    {SendID: "send-bad-6"},
		"answered twice":     {SendID: "send-bad-7", Answers: []library.QueuedAnswer{good, good}},
		"notes and comments": {SendID: "send-bad-8", Comments: []library.QueuedComment{{PostID: out.PostID, Kind: librarydomain.ReplyVerdict, Text: "x"}}},
	}
	for want, in := range shape {
		if _, err := f.Library.SendAnswers(ctx, f.owner, out.ThreadID, in); !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
	}
	v := f.thread(t, out.ThreadID)
	if len(v.Replies) != 0 || v.Thread.Open != 4 {
		t.Fatalf("a refused send left %d replies, %d open", len(v.Replies), v.Thread.Open)
	}
	if got := f.inbox(t); len(got) != 0 {
		t.Fatalf("the agent got part of a refused send: %+v", got)
	}
	// The refused send's id is free: the corrected send goes through.
	if sent := f.send(t, out.ThreadID, library.SendAnswersInput{SendID: "send-bad-1", Answers: []library.QueuedAnswer{good}}); len(sent.Replies) != 1 || sent.Replayed {
		t.Fatalf("the corrected send: %+v", sent)
	}
}

// Answers alone never approve: the review stays open until its verdict comes.
func TestAnswersNeverApprove(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(2)})
	if err != nil {
		t.Fatal(err)
	}
	f.send(t, out.ThreadID, library.SendAnswersInput{SendID: "send-0003", Answers: []library.QueuedAnswer{
		{QuestionID: out.QuestionIDs[0], Choice: "B"}, {QuestionID: out.QuestionIDs[1], Decision: librarydomain.DecisionApprove}}})
	st, _, err := f.Library.QuestionState(ctx, f.a, out.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionOpen {
		t.Fatalf("the review after all answers: %+v %v", st, err)
	}
}

// largestSend answers every question of both versions, with as many comments
// as a send takes and the verdict.
func largestSend(first, second library.ShowOutput) library.SendAnswersInput {
	in := library.SendAnswersInput{SendID: "send-largest", Review: &library.QueuedReview{QuestionID: second.QuestionID, Verdict: librarydomain.VerdictApprove}}
	for i := 0; i < library.MaxSendComments; i++ {
		in.Comments = append(in.Comments, library.QueuedComment{PostID: second.PostID, Kind: librarydomain.ReplyNote, Text: "Note"})
	}
	for _, id := range append(append([]string{}, first.QuestionIDs...), second.QuestionIDs...) {
		in.Answers = append(in.Answers, library.QueuedAnswer{QuestionID: id, Text: "ok"})
	}
	return in
}

// The largest send, behind older replies, still reaches the agent whole: the
// older ones first, then all of the send in one inbox.
func TestLargestSendArrivesWhole(t *testing.T) {
	f := setup(t)
	first := f.postAsking(t, "r1", manyQuestions(100))
	second, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "v2", ThreadID: first.ThreadID, RetryID: "r2", Review: true,
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(100)})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: first.PostID, Kind: librarydomain.ReplyNote, Text: "Earlier"}); err != nil {
			t.Fatal(err)
		}
	}
	in := largestSend(first, second)
	if sent := f.send(t, first.ThreadID, in); len(sent.Replies) != 301 || sent.Open != 0 {
		t.Fatalf("receipt: %d replies, %d open", len(sent.Replies), sent.Open)
	}
	resp, err := f.Library.Responses(ctx, f.a)
	if err != nil || len(resp.Items) != 5 {
		t.Fatalf("the first inbox has %d items, want the 5 older replies: %v", len(resp.Items), err)
	}
	if err := f.Library.Ack(ctx, f.a, resp.Cursor); err != nil {
		t.Fatal(err)
	}
	resp, err = f.Library.Responses(ctx, f.a)
	if err != nil || len(resp.Items) != 301 {
		t.Fatalf("the send arrived as %d items, want all 301: %v", len(resp.Items), err)
	}
	if last := resp.Items[300]; last.Verdict != librarydomain.VerdictApprove || resp.Items[0].Kind != librarydomain.ReplyNote || resp.Items[100].QuestionID != first.QuestionIDs[0] {
		t.Fatalf("order: first %+v, last %+v", resp.Items[0], last)
	}
}

// sentWith posts a version for review with one question, and sends a verdict
// and an answer with n comments: the first on a part, the others on the whole of it.
func sentWith(t *testing.T, f *fixture, n int) library.ShowOutput {
	t.Helper()
	post, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(1)})
	if err != nil {
		t.Fatal(err)
	}
	in := library.SendAnswersInput{SendID: "send-with-comments", Answers: []library.QueuedAnswer{{QuestionID: post.QuestionIDs[0], Text: "ok"}},
		Review: &library.QueuedReview{QuestionID: post.QuestionID, Verdict: librarydomain.VerdictApprove}}
	for i := range n {
		c := library.QueuedComment{PostID: post.PostID, Kind: librarydomain.ReplyNote, Text: "Clarify this"}
		if i == 0 {
			c.Kind, c.Spot = librarydomain.ReplyComment, &library.Spot{Block: "changes"}
		}
		in.Comments = append(in.Comments, c)
	}
	f.send(t, post.ThreadID, in)
	return post
}

// A wait gives the decision and says how many comments came with it. They stay
// unread until the inbox gives them.
func TestAWaitTellsOfTheCommentsSentWithTheAnswer(t *testing.T) {
	for n, want := range []string{"", "There is 1 comment: run `cadenza inbox`.", "There are 2 comments: run `cadenza inbox`."} {
		f := setup(t)
		post := sentWith(t, f, n)
		// Sent on its own: not a part of the answer.
		if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: post.PostID, Kind: librarydomain.ReplyNote, Text: "Later"}); err != nil {
			t.Fatal(err)
		}
		said := func() (review, all string) {
			t.Helper()
			st, _, err := f.Library.QuestionState(ctx, f.a, post.QuestionID)
			mustOK(t, err)
			answers, err := f.Library.PostAnswers(ctx, f.a, post.PostID)
			mustOK(t, err)
			if st.Answer == nil || st.Answer.Verdict != librarydomain.VerdictApprove {
				t.Fatalf("the decision: %+v", st)
			}
			return st.NextStep, answers.NextStep
		}
		if review, all := said(); review != want || all != want {
			t.Errorf("%d comments: a review says %q, a post %q; want %q", n, review, all, want)
		}
		st, _, err := f.Library.QuestionState(ctx, f.a, post.QuestionID)
		mustOK(t, err)
		mustOK(t, f.Library.AckReplies(ctx, f.a, 0, []string{st.Answer.ID}))
		resp, err := f.Library.Responses(ctx, f.a)
		if err != nil || len(resp.Items) != n+2 { // with the plain answer and the later note
			t.Fatalf("%d comments: the inbox has %d items, %v", n, len(resp.Items), err)
		}
		mustOK(t, f.Library.Ack(ctx, f.a, resp.Cursor))
		if review, all := said(); review != "" || all != "" {
			t.Errorf("read already: %q, %q", review, all)
		}
	}
}
