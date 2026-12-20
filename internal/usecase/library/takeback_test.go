package library_test

import (
	"strings"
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

// Taking back a reply revokes the grants its attached artifacts gave, and
// records each revocation.
func TestTakeBackRevokesReplyGrants(t *testing.T) {
	f := setup(t)
	up := f.upload(t, "Brand guide", "guide")
	thread := f.post(t, "Checkout")
	q, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: thread, Text: "Which colours?", RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	ans, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Text: "See the guide",
		Artifacts: []string{up.ArtifactID}})
	if err != nil {
		t.Fatal(err)
	}
	if !readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("the reply's grant opens the artifact until it is taken back")
	}
	gs, err := f.Permission.Grants(ctx, f.owner)
	if err != nil || len(gs.Grants) != 1 {
		t.Fatalf("one reply grant: %+v %v", gs, err)
	}
	grantID := gs.Grants[0].ID
	if err := f.Library.TakeBack(ctx, f.owner, ans.ReplyID); err != nil {
		t.Fatal(err)
	}
	if gs, _ := f.Permission.Grants(ctx, f.owner); len(gs.Grants) != 0 {
		t.Fatalf("the reply's grant is gone: %+v", gs)
	}
	if readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("the agent can no longer read the artifact")
	}
	evs, err := f.Store.Events().ListEvents(ctx, f.owner, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == eventlogdomain.EventAccessRevoked && e.RefID == grantID && e.ThreadID == up.ArtifactID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the grant's revocation event names it and its artifact: %+v", evs)
	}
}

// Two replies attach the same artifact to one machine. Taking back the first
// keeps the machine's access for the second; taking back the second revokes
// the grant.
func TestTakeBackOneReplyKeepsGrantForAnother(t *testing.T) {
	f := setup(t)
	up := f.upload(t, "Brand guide", "guide")
	postID := firstPostID(t, f, f.post(t, "Checkout"))
	firstID := replyAttaching(t, f, postID, "first", up.ArtifactID)
	secondID := replyAttaching(t, f, postID, "second", up.ArtifactID)
	if !readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("the replies' grant opens the artifact")
	}
	grantID := onlyGrantID(t, f)
	if err := f.Library.TakeBack(ctx, f.owner, firstID); err != nil {
		t.Fatal(err)
	}
	if !readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("the second reply still needs the grant")
	}
	if got := onlyGrantID(t, f); got != grantID {
		t.Fatalf("the shared grant changed from %s to %s", grantID, got)
	}
	if hasRevokedEvent(t, f, grantID) {
		t.Fatal("taking back the first reply must not revoke the grant")
	}
	if err := f.Library.TakeBack(ctx, f.owner, secondID); err != nil {
		t.Fatal(err)
	}
	if readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("taking back the last reply revokes the grant")
	}
	if gs, err := f.Permission.Grants(ctx, f.owner); err != nil || len(gs.Grants) != 0 {
		t.Fatalf("the grant is gone: %+v %v", gs, err)
	}
	if !hasRevokedEvent(t, f, grantID) {
		t.Fatal("the final take-back revokes the grant with its event")
	}
}

func firstPostID(t *testing.T, f *fixture, thread string) string {
	t.Helper()
	view, err := f.Library.ThreadView(ctx, f.owner, thread)
	if err != nil {
		t.Fatal(err)
	}
	return view.Posts[0].ID
}

func replyAttaching(t *testing.T, f *fixture, postID, text, artifact string) string {
	t.Helper()
	out, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: postID, Kind: librarydomain.ReplyNote,
		Text: text, Artifacts: []string{artifact}})
	if err != nil {
		t.Fatal(err)
	}
	return out.ReplyID
}

func onlyGrantID(t *testing.T, f *fixture) string {
	t.Helper()
	gs, err := f.Permission.Grants(ctx, f.owner)
	if err != nil || len(gs.Grants) != 1 {
		t.Fatalf("want one grant: %+v %v", gs, err)
	}
	return gs.Grants[0].ID
}

func hasRevokedEvent(t *testing.T, f *fixture, grantID string) bool {
	t.Helper()
	evs, err := f.Store.Events().ListEvents(ctx, f.owner, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if e.Kind == eventlogdomain.EventAccessRevoked && e.RefID == grantID {
			return true
		}
	}
	return false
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
	err = f.Library.TakeBack(ctx, f.owner, ans.ReplyID)
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("after the agent acknowledged it: %v", err)
	}
	if strings.Contains(err.Error(), ans.ReplyID) || !strings.Contains(err.Error(), "already has your reply") {
		t.Fatalf("the refusal is in plain words, without the reply's id (F-13): %v", err)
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
