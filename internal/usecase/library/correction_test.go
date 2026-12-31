package library_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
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

// A correction is only for the session that got the first answer. Once the
// owner took editing from it, the correction is refused, and nobody gets it.
func TestCorrectionNeverReachesAnotherSession(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	q, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, Text: "Postgres?", Choices: []string{"yes", "no"}, RetryID: "q1"})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Choice: "yes"})
	mustOK(t, err)
	f.pickUp(t, f.ed)
	grants, _ := f.Permission.Grants(ctx, f.owner)
	mustOK(t, f.Permission.RemoveGrant(ctx, f.owner, grants.Grants[0].ID))
	_, err = f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Choice: "no", Again: true})
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "can't edit this artifact any more") {
		t.Fatalf("want a refusal that says why: %v", err)
	}
	for _, a := range []library.Actor{f.a, f.ed} {
		if resp, err := f.Library.Responses(ctx, a); err != nil || len(resp.Items) != 0 {
			t.Fatalf("%s got %+v %v", a.SessionID, resp.Items, err)
		}
	}
}

// ends are the ways an agent session ends.
var ends = map[string]func(t *testing.T, f *fixture){
	"revoked": func(t *testing.T, f *fixture) { mustOK(t, f.Access.RevokeSession(ctx, f.owner, f.a.SessionID)) },
	"its CLI removed": func(t *testing.T, f *fixture) {
		mustOK(t, f.Access.RemoveMachine(ctx, f.owner, f.a.MachineID))
	},
	"seven days without use": func(_ *testing.T, f *fixture) { f.Clock.Advance(accessdomain.SessionKeyIdleTTL) },
}

// A session that ended after its key was checked gets no waiting answer: the
// read of the answer itself finds out.
func TestAnEndedMakerGetsNoWaitingAnswer(t *testing.T) {
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			ask, _ := askAnswered(t, f, false)
			end(t, f)
			if st, _, err := f.Library.QuestionState(ctx, f.a, ask.QuestionID); !kernel.Is(err, kernel.KindUnauthorized) || st.Answer != nil {
				t.Fatalf("the ended session got %+v, %v; want a refusal that says it ended", st.Answer, err)
			}
		})
	}
}

// endsBeforeAnswer ends the session once a post's wait has found that it may
// read the answers, before it reads them.
type endsBeforeAnswer struct {
	library.Store
	end func()
}

func (s endsBeforeAnswer) MadeBy(ctx context.Context, owner kernel.OwnerID, sessionID string, ids []string, used time.Time) (map[string]bool, bool, error) {
	made, live, err := s.Store.MadeBy(ctx, owner, sessionID, ids, used)
	s.end()
	return made, live, err
}

func TestAMakerThatEndsDuringItsPostsWaitGetsNoAnswer(t *testing.T) {
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1",
				Attachments: []library.AttachmentInput{f.progress(t)}, Questions: []library.PostQuestion{{Text: "Ship?"}}})
			mustOK(t, err)
			_, err = f.Library.Answer(ctx, f.owner, out.QuestionIDs[0], library.AnswerInput{Text: "ship it"})
			mustOK(t, err)
			s := library.NewService(library.Deps{Store: endsBeforeAnswer{f.Store.Library(), func() { end(t, f) }}, Publisher: f.Bus,
				Clock: f.Clock, Files: f.Files, Sessions: f.Access, Permissions: f.Permission})
			if got, err := s.PostAnswers(ctx, f.a, out.PostID); !kernel.Is(err, kernel.KindUnauthorized) || len(got.Items) != 0 {
				t.Fatalf("the ended session got %+v, %v; want a refusal that says it ended", got.Items, err)
			}
		})
	}
}

// answersEnded gives, for each answer in the thread, whether the app is told
// that its session has ended.
func answersEnded(t *testing.T, f *fixture, thread string) []bool {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, thread)
	mustOK(t, err)
	var out []bool
	for _, r := range v.Replies {
		out = append(out, r.SessionEnded)
	}
	return out
}

// Nobody would pick up a correction for a session that has ended: it is
// refused with what to do instead, and nothing is stored or changed.
func TestCorrectionRefusedOnceTheSessionEnded(t *testing.T) {
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			out := reviewed(t, f, librarydomain.VerdictApprove)
			end(t, f)
			_, err := f.Library.Answer(ctx, f.owner, out.QuestionID,
				library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "bigger", Again: true})
			var ke *kernel.Error
			if !errors.As(err, &ke) || ke.Kind != kernel.KindConflict || !strings.Contains(ke.Msg, "has ended") ||
				!strings.Contains(ke.Fix, "add a comment instead, and choose the agent that gets it") {
				t.Fatalf("want a refusal that says why and points to a comment: %v", err)
			}
			if got := answersEnded(t, f, out.ThreadID); !slices.Equal(got, []bool{true}) {
				t.Fatalf("the app is told before you type: %v", got)
			}
			if s := threadStatus(t, f, out.ThreadID); s != librarydomain.ThreadApproved {
				t.Fatalf("a refused correction changed the status: %s", s)
			}
		})
	}
}

// A session that is only idle still gets the correction. When it ends before
// picking it up the app is told, and taking it back still works.
func TestWaitingCorrectionWhoseSessionEnds(t *testing.T) {
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			out := reviewed(t, f, librarydomain.VerdictApprove)
			f.Clock.Advance(accessdomain.SessionKeyIdleTTL - time.Second)
			fix, err := f.Library.Answer(ctx, f.owner, out.QuestionID,
				library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "bigger", Again: true})
			mustOK(t, err)
			if got := answersEnded(t, f, out.ThreadID); !slices.Equal(got, []bool{false, false}) {
				t.Fatalf("an idle session has not ended: %v", got)
			}
			end(t, f)
			if got := answersEnded(t, f, out.ThreadID); !slices.Equal(got, []bool{true, true}) {
				t.Fatalf("after it ended: %v", got)
			}
			mustOK(t, f.Library.TakeBack(ctx, f.owner, fix.ReplyID))
			if s := threadStatus(t, f, out.ThreadID); s != librarydomain.ThreadApproved {
				t.Fatalf("the first verdict stands again: %s", s)
			}
		})
	}
}

// An expired session that is resumed gets a new key: it is live again, and
// the correction that waited for it is delivered.
func TestWaitingCorrectionReachesAResumedSession(t *testing.T) {
	f := setup(t)
	out := reviewed(t, f, librarydomain.VerdictApprove)
	fix, err := f.Library.Answer(ctx, f.owner, out.QuestionID,
		library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "bigger", Again: true})
	mustOK(t, err)
	ends["seven days without use"](t, f)
	_, resumed := f.Session(t, f.mk, "session-1")
	if got := answersEnded(t, f, out.ThreadID); !slices.Equal(got, []bool{false, false}) {
		t.Fatalf("a resumed session has not ended: %v", got)
	}
	if resp, err := f.Library.Responses(ctx, resumed); err != nil || len(resp.Items) != 1 || resp.Items[0].ID != fix.ReplyID {
		t.Fatalf("the resumed session's inbox: %+v %v", resp.Items, err)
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
	told := *spot
	told.Version = 1
	if err != nil || st.Answer.Spot == nil || *st.Answer.Spot != told || st.Answer.PostID != out.PostID {
		t.Fatalf("the agent gets the spot: %+v %v", st.Answer, err)
	}
	v, err := f.Library.ThreadView(ctx, f.owner, out.ThreadID)
	if err != nil || len(v.Replies) != 1 || v.Replies[0].Spot == nil || v.Replies[0].Spot.Block != "summary" {
		t.Fatalf("the app gets the spot: %+v %v", v.Replies, err)
	}
}

// continued is f.a asking in an artifact another session made (next), which
// the owner lets it edit: its answer was picked up and then corrected. The
// correction is picked up too when pickUp is set.
func continued(t *testing.T, f *fixture, pickUp bool) (q library.AskOutput, first, fix string, next library.Actor) {
	t.Helper()
	_, next = f.Session(t, f.mk, "session-2")
	made, err := f.Library.Show(ctx, next, library.ShowInput{Title: "Task", RetryID: "r1", Attachments: []library.AttachmentInput{f.progress(t)}})
	mustOK(t, err)
	_, err = f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: made.ThreadID, Scope: permissiondomain.ScopeSession,
		SubjectID: f.a.SessionID, CanEdit: true})
	mustOK(t, err)
	q, err = f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: made.ThreadID, Text: "Postgres?", Choices: []string{"yes", "no"}, RetryID: "q1"})
	mustOK(t, err)
	ans, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Choice: "yes"})
	mustOK(t, err)
	mustOK(t, f.Library.AckReplies(ctx, f.a, 0, []string{ans.ReplyID}))
	fixed, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Choice: "no", Again: true})
	mustOK(t, err)
	if pickUp {
		mustOK(t, f.Library.AckReplies(ctx, f.a, 0, []string{fixed.ReplyID}))
	}
	return q, ans.ReplyID, fixed.ReplyID, next
}

// waitGives checks the answer wait hands a, and that a can acknowledge it.
func waitGives(t *testing.T, f *fixture, a library.Actor, question, reply string, correction bool) {
	t.Helper()
	st, _, err := f.Library.QuestionState(ctx, a, question)
	mustOK(t, err)
	if st.Answer == nil || st.Answer.ID != reply || st.Answer.Correction != correction {
		t.Fatalf("%s waits and gets %+v, want %s (correction %t)", a.SessionID, st.Answer, reply, correction)
	}
	mustOK(t, f.Library.AckReplies(ctx, a, 0, []string{reply}))
}

// A correction stays with the session that got the first answer, in its
// inbox, wait and acknowledgement alike. The session that made the artifact
// reads the first answer, and can't pick the correction up.
func TestPendingCorrectionStaysWithItsSession(t *testing.T) {
	f := setup(t)
	q, first, fix, next := continued(t, f, false)
	if resp, err := f.Library.Responses(ctx, next); err != nil || len(resp.Items) != 0 {
		t.Fatalf("the next session got %+v %v", resp.Items, err)
	}
	waitGives(t, f, next, q.QuestionID, first, false)
	if err := f.Library.AckReplies(ctx, next, 0, []string{fix}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the next session picked up a correction that is not for it: %v", err)
	}
	if resp, err := f.Library.Responses(ctx, f.a); err != nil || len(resp.Items) != 1 || resp.Items[0].ID != fix || !resp.Items[0].Correction {
		t.Fatalf("the first session's inbox: %+v %v", resp.Items, err)
	}
	waitGives(t, f, f.a, q.QuestionID, fix, true)
	waitGives(t, f, next, q.QuestionID, fix, false)
}

// Once the correction was picked up, it is the answer the artifact's maker
// reads, and acknowledging it works: `cadenza wait` ends.
func TestNextSessionReadsAPickedUpCorrection(t *testing.T) {
	f := setup(t)
	q, _, fix, next := continued(t, f, true)
	waitGives(t, f, next, q.QuestionID, fix, false)
	_, stranger := f.Session(t, f.mk, "session-3")
	if err := f.Library.AckReplies(ctx, stranger, 0, []string{fix}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a session that did not make the artifact acknowledged it: %v", err)
	}
}

// Taking back a correction changes the status only while it is the newest
// verdict, and an earlier OK comes back only when it stood right before.
func TestTakingBackAVerdictKeepsWhatCameAfterOrBetween(t *testing.T) {
	changes := library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "bigger"}
	again := changes
	again.Again = true
	second := func(t *testing.T, f *fixture, v library.ShowOutput, in library.AnswerInput) string {
		t.Helper()
		f.Clock.Advance(time.Second)
		q, err := f.Library.Ask(ctx, f.a, library.AskInput{Review: true, PostID: v.PostID, Text: "And now?", RetryID: "second"})
		mustOK(t, err)
		ans, err := f.Library.Answer(ctx, f.owner, q.QuestionID, in)
		mustOK(t, err)
		return ans.ReplyID
	}
	correct := func(t *testing.T, f *fixture, v library.ShowOutput) string {
		t.Helper()
		f.Clock.Advance(time.Second)
		ans, err := f.Library.Answer(ctx, f.owner, v.QuestionID, again)
		mustOK(t, err)
		return ans.ReplyID
	}
	set := func(t *testing.T, f *fixture, v library.ShowOutput, status string) {
		t.Helper()
		f.Clock.Advance(time.Second)
		mustOK(t, f.Library.SetThreadStatus(ctx, f.owner, v.ThreadID, library.ThreadStatusInput{Status: status, PostID: v.PostID}))
	}
	for _, c := range []struct {
		name string
		do   func(t *testing.T, f *fixture, v library.ShowOutput) (takeBack string)
		want string
	}{
		{"a newer review asked for changes", func(t *testing.T, f *fixture, v library.ShowOutput) string {
			fix := correct(t, f, v)
			second(t, f, v, changes)
			return fix
		}, librarydomain.ThreadChangesRequested},
		{"another review asked for changes before the correction", func(t *testing.T, f *fixture, v library.ShowOutput) string {
			second(t, f, v, changes)
			return correct(t, f, v)
		}, librarydomain.ThreadChangesRequested},
		{"the owner reopened the artifact before the correction", func(t *testing.T, f *fixture, v library.ShowOutput) string {
			set(t, f, v, librarydomain.ThreadActive)
			return correct(t, f, v)
		}, librarydomain.ThreadActive},
		{"the owner approved it after the correction", func(t *testing.T, f *fixture, v library.ShowOutput) string {
			fix := correct(t, f, v)
			set(t, f, v, librarydomain.ThreadApproved)
			return fix
		}, librarydomain.ThreadApproved},
		{"a first answer to a second review", func(t *testing.T, f *fixture, v library.ShowOutput) string {
			return second(t, f, v, changes)
		}, librarydomain.ThreadApproved},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t)
			v := reviewed(t, f, librarydomain.VerdictApprove)
			mustOK(t, f.Library.TakeBack(ctx, f.owner, c.do(t, f, v)))
			if got := threadStatus(t, f, v.ThreadID); got != c.want {
				t.Fatalf("status %s, want %s", got, c.want)
			}
		})
	}
}
