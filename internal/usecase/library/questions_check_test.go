package library_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Waiting on a post ends when the owner deletes its artifact, as waiting on
// one question does, and works again after Undo.
func TestPostAnswersOfADeletedArtifact(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(2))
	mustOK(t, f.Library.Delete(ctx, f.owner, out.ThreadID))
	st, err := f.Library.PostAnswers(ctx, f.a, out.PostID)
	if !kernel.Is(err, kernel.KindNotFound) || !strings.Contains(err.Error(), "deleted") {
		t.Fatalf("waiting on the post: status %q, %d open, error %v", st.Status, st.Open, err)
	}
	mustOK(t, f.Library.Restore(ctx, f.owner, out.ThreadID))
	if st, err := f.Library.PostAnswers(ctx, f.a, out.PostID); err != nil || st.Open != 2 {
		t.Fatalf("after Undo: %+v %v", st, err)
	}
}

// What another session picked up is marked, so the reader doesn't try to
// acknowledge it: the owner sent the answer to another agent that may edit.
func TestPostAnswersMarksHistory(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(2))
	_, next := f.Session(t, f.mk, "session-2")
	_, err := f.Permission.SetAgentsEdit(ctx, f.owner, string(permissiondomain.AgentsEditEachOther))
	mustOK(t, err)
	rep, err := f.Library.Answer(ctx, f.owner, out.QuestionIDs[0], library.AnswerInput{Choice: "A", SessionID: next.SessionID})
	mustOK(t, err)
	mustOK(t, f.Library.AckReplies(ctx, next, 0, []string{rep.ReplyID}))
	st, err := f.Library.PostAnswers(ctx, f.a, out.PostID)
	if err != nil || st.Items[0].Answer == nil || !st.Items[0].History || st.Items[1].History {
		t.Fatalf("items %+v %v", st.Items, err)
	}
}

// A later session the owner lets edit goes on with the artifact. What its post says
// about older questions must be something it can do.
func TestEarlierQuestionsWarningCanBeFollowed(t *testing.T) {
	f := setup(t)
	first := f.postAsking(t, "r1", manyQuestions(2))
	_, next := f.Session(t, f.mk, "session-2")
	_, err := f.Permission.SetAgentsEdit(ctx, f.owner, string(permissiondomain.AgentsEditEachOther))
	mustOK(t, err)
	second, err := f.Library.Show(ctx, next, library.ShowInput{Title: "v2", ThreadID: first.ThreadID, RetryID: "r2", BaseVersion: 1,
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(1)})
	mustOK(t, err)
	if len(second.Warnings) != 1 || strings.Contains(second.Warnings[0], "withdraw") || !strings.HasPrefix(second.Warnings[0], "2 open questions another session asked") {
		t.Fatalf("warnings for another session's questions: %q", second.Warnings)
	}
	f.Clock.Advance(time.Second)
	third, err := f.Library.Show(ctx, next, library.ShowInput{Title: "v3", ThreadID: first.ThreadID, RetryID: "r3", BaseVersion: 2,
		Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	if len(third.Warnings) != 2 || !strings.HasSuffix(third.Warnings[0], "`cadenza withdraw <id>`: "+second.QuestionIDs[0]) {
		t.Fatalf("the warning must name the session's own question: %q", third.Warnings)
	}
}

// Earlier means an earlier version, not an earlier moment: two posts in one
// millisecond, and the retry of the first one.
func TestEarlierQuestionsGoByVersion(t *testing.T) {
	f := setup(t)
	first := f.postAsking(t, "r1", manyQuestions(12))
	in := library.ShowInput{Title: "v2", ThreadID: first.ThreadID, RetryID: "r2", BaseVersion: 1, Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(1)}
	second, err := f.Library.Show(ctx, f.a, in)
	if err != nil || len(second.Warnings) != 1 || !strings.HasPrefix(second.Warnings[0], "12 open questions") || !strings.HasSuffix(second.Warnings[0], " and 2 more") {
		t.Fatalf("warnings %q %v", second.Warnings, err)
	}
	if again := f.postAsking(t, "r1", manyQuestions(12)); len(again.Warnings) != 0 {
		t.Fatalf("the first post's retry warns of a later version's questions: %q", again.Warnings)
	}
}

// When one item of a send is refused, the error says which one, as something
// wrong with the send: "not found" would read as the artifact being gone.
func TestSendErrorNamesTheItem(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(3))
	bad := out.QuestionIDs[2]
	good := library.QueuedAnswer{QuestionID: out.QuestionIDs[0], Choice: "A"}
	note := library.QueuedComment{PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: "Note"}
	for name, c := range map[string]struct {
		in   library.SendAnswersInput
		want string
	}{
		"too long":        {library.SendAnswersInput{Answers: []library.QueuedAnswer{good, {QuestionID: bad, Text: strings.Repeat("x", library.MaxReplyText+1)}}}, bad},
		"empty":           {library.SendAnswersInput{Answers: []library.QueuedAnswer{good, {QuestionID: bad}}}, bad},
		"not a choice":    {library.SendAnswersInput{Answers: []library.QueuedAnswer{{QuestionID: out.QuestionIDs[0], Choice: "Z"}}}, out.QuestionIDs[0]},
		"unknown":         {library.SendAnswersInput{Answers: []library.QueuedAnswer{good, {QuestionID: "q_unknown", Text: "x"}}}, "q_unknown"},
		"empty comment":   {library.SendAnswersInput{Comments: []library.QueuedComment{note, {PostID: out.PostID, Kind: librarydomain.ReplyNote}}}, "comment 2"},
		"unknown version": {library.SendAnswersInput{Comments: []library.QueuedComment{note, {PostID: "p_unknown", Kind: librarydomain.ReplyNote, Text: "x"}}}, "comment 2"},
	} {
		c.in.SendID = "send-0001"
		_, err := f.Library.SendAnswers(ctx, f.owner, out.ThreadID, c.in)
		if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "nothing was sent") {
			t.Errorf("%s: %v does not name %s", name, err, c.want)
		}
	}
}

// The agent can tell what was sent together, in its inbox and waiting on the
// post.
func TestAgentReadsTheSendID(t *testing.T) {
	f := setup(t)
	out := f.postAsking(t, "r1", manyQuestions(2))
	q := out.QuestionIDs[0]
	f.send(t, out.ThreadID, library.SendAnswersInput{SendID: "send-1234", Answers: []library.QueuedAnswer{{QuestionID: q, Choice: "A"}}})
	if got := f.inbox(t)[q].SendID; got != "send-1234" {
		t.Errorf("inbox: send id %q", got)
	}
	st, err := f.Library.PostAnswers(ctx, f.a, out.PostID)
	if err != nil || st.Items[0].Answer == nil || st.Items[0].Answer.SendID != "send-1234" {
		t.Errorf("waiting on the post: %+v %v", st.Items, err)
	}
}

// A closed question named by itself refuses the call, wherever its post
// stands among the ids.
func TestWithdrawRefusesAClosedQuestionInAnyOrder(t *testing.T) {
	f := setup(t)
	p := f.postAsking(t, "r1", manyQuestions(2))
	q := p.QuestionIDs[1]
	_, err := f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Text: "done"})
	mustOK(t, err)
	for _, ids := range [][]string{{p.PostID, q}, {q, p.PostID}} {
		out, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: ids})
		if !kernel.Is(err, kernel.KindConflict) || f.thread(t, p.ThreadID).Thread.Open != 1 {
			t.Fatalf("%v: withdrew %d, %v", ids, len(out.Withdrawn), err)
		}
	}
}

// A key names one question of a post, also for one asked later. A question
// taken back or replaced leaves its key to the next.
func TestLaterQuestionNeedsItsOwnKey(t *testing.T) {
	f := setup(t)
	p := f.postAsking(t, "r1", manyQuestions(2))
	ask := func(retryID, replaces string) (library.AskOutput, error) {
		return f.Library.Ask(ctx, f.a, library.AskInput{Text: "Other?", PostID: p.PostID, Key: "d01", RetryID: retryID, Replaces: replaces})
	}
	if _, err := ask("q1", ""); !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), p.QuestionIDs[0]) {
		t.Fatalf("a key in use: %v", err)
	}
	second, err := ask("q2", p.QuestionIDs[0])
	mustOK(t, err)
	if again, err := ask("q2", p.QuestionIDs[0]); err != nil || again.QuestionID != second.QuestionID {
		t.Fatalf("the retry: %+v %v", again, err)
	}
	_, err = f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{second.QuestionID}})
	mustOK(t, err)
	_, err = ask("q3", "")
	mustOK(t, err)
}

// The same ask twice at once is one question, also with a key.
func TestSameKeyedAskAtOnce(t *testing.T) {
	f := setup(t)
	p := f.postAsking(t, "r1", manyQuestions(1))
	ids, errs := make(chan string, 8), make(chan error, 8)
	start := make(chan struct{})
	for range 8 {
		go func() {
			<-start
			out, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Late?", PostID: p.PostID, Key: "late", RetryID: "q1"})
			ids <- out.QuestionID
			errs <- err
		}()
	}
	close(start)
	first := ""
	for range 8 {
		id, err := <-ids, <-errs
		if first == "" {
			first = id
		}
		if err != nil || id != first {
			t.Fatalf("got %s %v, want %s", id, err, first)
		}
	}
}

// An ask whose answer got lost says the same on the retry, warning included.
func TestAskRetryRepeatsTheWarning(t *testing.T) {
	f := setup(t)
	p := f.postAsking(t, "r1", manyQuestions(1))
	in := library.AskInput{Text: "Other?", PostID: p.PostID, At: "missing", RetryID: "q1"}
	first, err := f.Library.Ask(ctx, f.a, in)
	if err != nil || len(first.Warnings) != 1 {
		t.Fatalf("%+v %v", first, err)
	}
	if retry, err := f.Library.Ask(ctx, f.a, in); err != nil || !reflect.DeepEqual(retry, first) {
		t.Fatalf("retry %+v %v, want %+v", retry, err, first)
	}
}

// A send at the same moment as anything else that closes its question: one
// of the two is stored. The same send twice is stored once, and both succeed.
func TestSendRacesEverythingElse(t *testing.T) {
	f := setup(t)
	p := f.postAsking(t, "r1", manyQuestions(5))
	send := func(key, id string) error {
		_, err := f.Library.SendAnswers(ctx, f.owner, p.ThreadID, library.SendAnswersInput{SendID: key + id, Answers: []library.QueuedAnswer{{QuestionID: id, Text: "answer"}}})
		return err
	}
	others := []struct {
		name string
		do   func(id string) error
	}{
		{"dismiss", func(id string) error { return f.Library.Dismiss(ctx, f.owner, id) }},
		{"replace", func(id string) error {
			_, err := f.Library.Ask(ctx, f.a, library.AskInput{PostID: p.PostID, Text: "Instead?", Replaces: id, RetryID: "instead"})
			return err
		}},
		{"withdraw", func(id string) error {
			_, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{id}})
			return err
		}},
		{"another send", func(id string) error { return send("second-", id) }},
		{"the same send", func(id string) error { return send("first-", id) }},
	}
	for i, o := range others {
		id, start, errs := p.QuestionIDs[i], make(chan struct{}), make(chan error, 2)
		for _, do := range []func() error{func() error { return send("first-", id) }, func() error { return o.do(id) }} {
			go func() { <-start; errs <- do() }()
		}
		close(start)
		won, lost := <-errs, <-errs
		if won != nil {
			won, lost = lost, won
		}
		if same := o.name == "the same send"; won != nil || same && lost != nil || !same && !kernel.Is(lost, kernel.KindConflict) {
			t.Errorf("%s: %v and %v", o.name, won, lost)
		}
		replies := 0
		v := f.thread(t, p.ThreadID)
		for _, r := range v.Replies {
			if r.QuestionID == id {
				replies++
			}
		}
		answered := v.Questions[i].Status == librarydomain.QuestionAnswered
		if v.Questions[i].ID != id || v.Questions[i].Status == librarydomain.QuestionOpen || replies > 1 || answered != (replies == 1) {
			t.Errorf("%s: question is %s with %d replies", o.name, v.Questions[i].Status, replies)
		}
	}
}
