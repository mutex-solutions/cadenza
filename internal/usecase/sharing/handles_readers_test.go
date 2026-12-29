package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// nameless has who go by their handle alone.
func (f *fixture) nameless(t *testing.T, who kernel.OwnerID) {
	t.Helper()
	none := ""
	_, err := f.Sharing.SetPeople(ctx, who, sharing.PeopleInput{Name: &none})
	must(t, err)
}

// movesAway has Bao block from and take another handle.
func (f *fixture) movesAway(t *testing.T, from kernel.OwnerID) {
	t.Helper()
	must(t, f.Sharing.Block(ctx, f.bao, string(from), true))
	must(t, f.choose(f.bao, "quiet.place"))
}

// edits lets who edit Ana's artifact.
func (f *fixture) edits(t *testing.T, who kernel.OwnerID, handle string) library.Reach {
	t.Helper()
	f.gives(t, "@"+handle, librarydomain.RoleEdit)
	f.decides(t, who, sharingdomain.ShareAcceptOnce)
	x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, librarydomain.RoleEdit)
	must(t, err)
	return x
}

func (f *fixture) latest(t *testing.T) string {
	t.Helper()
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	return posts[len(posts)-1].ID
}

func names(t *testing.T, what, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) || strings.Contains(got, "quiet.place") {
		t.Errorf("%s: %q, want %q in it", what, got, want)
	}
}

// What an agent reads of invited people names each as its person knows them:
// their words, a new version of theirs, and why a post is refused.
func TestAnAgentReadsAnInvitedWriterByTheHandleItsPersonKnows(t *testing.T) {
	f := setup(t)
	f.publish(t, f.artifact)
	_, reader := f.Session(t, f.Machine(t, "desk"), "session-2")
	_, err := f.Permission.SetLevel(ctx, f.ana, permissiondomain.LevelEverything)
	must(t, err)
	must(t, f.Library.Acknowledge(ctx, reader, library.AckInput{Versions: []library.ArtifactVersion{{ArtifactID: f.artifact, Version: 2}}}))
	x := f.edits(t, f.bao, "bao")
	_, err = f.Library.AddReplyAs(ctx, x, library.ReplyInput{PostID: f.latest(t), Kind: librarydomain.ReplyNote, Text: "good"})
	must(t, err)
	_, err = f.Library.PutBackAs(ctx, x, library.PutBackInput{Version: 1, BaseVersion: 2})
	must(t, err)
	inbox, err := f.Library.Responses(ctx, f.agent)
	must(t, err)
	if len(inbox.Items) != 1 {
		t.Fatalf("the inbox: %+v", inbox.Items)
	}
	names(t, "the comment in the inbox", inbox.Items[0].Text, "@bao")
	must(t, f.Library.Acknowledge(ctx, f.agent, library.AckInput{Cursor: inbox.Cursor}))
	f.movesAway(t, f.ana)

	opened, err := f.Library.ReadArtifact(ctx, f.agent, f.artifact, "")
	must(t, err)
	if len(opened.Decisions) != 1 || len(opened.Posts) != 3 || opened.Posts[2].MadeBy == nil {
		t.Fatalf("the artifact: %+v", opened)
	}
	names(t, "the comment", opened.Decisions[0].Text, "@bao")
	names(t, "who put a version back", opened.Posts[2].MadeBy.From, "@bao")
	news, err := f.Library.Responses(ctx, reader)
	must(t, err)
	if len(news.Updates) != 1 {
		t.Fatalf("the updates: %+v", news.Updates)
	}
	names(t, "the new version", news.Updates[0].Text, "@bao")
	_, err = f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", ThreadID: f.artifact, RetryID: "late", BaseVersion: 2,
		Attachments: []library.AttachmentInput{{File: &f.file}}})
	wantKind(t, err, kernel.KindConflict, "a post on an older version")
	names(t, "why it is refused", err.Error(), "@bao")
}

// Two people edit one artifact and one blocked the other: who was first is
// named to the second by the handle they know.
func TestWhoWasFirstIsNamedByTheHandleTheReaderKnows(t *testing.T) {
	f := setup(t)
	f.nameless(t, f.bao)
	q, err := f.Library.Ask(ctx, f.agent, library.AskInput{ThreadID: f.artifact, Text: "Ship it?", RetryID: "q1"})
	must(t, err)
	bao, chi := f.edits(t, f.bao, "bao"), f.edits(t, f.chi, "chi")
	_, err = f.Library.AnswerAs(ctx, bao, q.QuestionID, library.AnswerInput{Text: "yes"})
	must(t, err)
	d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Trip", Body: "one"})
	must(t, err)
	note, err := f.Library.PublishDraft(ctx, f.ana, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	f.artifact = note.ArtifactID
	baoNote, chiNote := f.edits(t, f.bao, "bao"), f.edits(t, f.chi, "chi")
	_, err = f.Library.SaveNote(ctx, baoNote, library.NoteSave{BaseVersion: 1, Body: "two"})
	must(t, err)
	f.movesAway(t, f.chi)

	_, err = f.Library.AnswerAs(ctx, chi, q.QuestionID, library.AnswerInput{Text: "no"})
	wantKind(t, err, kernel.KindConflict, "a second answer")
	names(t, "a second answer", err.Error(), "@bao just answered")
	_, err = f.Library.SaveNote(ctx, chiNote, library.NoteSave{BaseVersion: 1, Body: "three"})
	wantKind(t, err, kernel.KindConflict, "a late save")
	names(t, "a late save", err.Error(), "@bao changed the note")
}

// An answer an agent asks for again names who gave it as its person knows them.
func TestAnAgentReadsAnAnswerAgainByTheHandleItsPersonKnows(t *testing.T) {
	f := setup(t)
	q, err := f.Library.Ask(ctx, f.agent, library.AskInput{ThreadID: f.artifact, Text: "Ship it?", RetryID: "q1"})
	must(t, err)
	_, err = f.Library.AnswerAs(ctx, f.edits(t, f.bao, "bao"), q.QuestionID, library.AnswerInput{Text: "yes"})
	must(t, err)
	inbox, err := f.Library.Responses(ctx, f.agent)
	must(t, err)
	must(t, f.Library.Acknowledge(ctx, f.agent, library.AckInput{Cursor: inbox.Cursor}))
	f.movesAway(t, f.ana)

	again, _, err := f.Library.QuestionState(ctx, f.agent, q.QuestionID)
	must(t, err)
	if again.Answer == nil {
		t.Fatalf("the question: %+v", again)
	}
	names(t, "the answer", again.Answer.Text, "@bao")
}
