package library_test

// Who gets what the owner sent in an artifact that is deleted before it was
// picked up: the session that made it, and an editor only after Undo.

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// answered is an editor's question with the owner's answer to it.
func answered(t *testing.T, f *together, a library.Actor) library.ShowOutput {
	t.Helper()
	post := askOnPost(t, f.fixture, a, library.ShowInput{Title: "Plan", ThreadID: f.art, RetryID: "asks", BaseVersion: 1})
	_, err := f.Library.Answer(ctx, f.owner, post.QuestionIDs[0], library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	return post
}

func TestTheMakerGetsItsAnswerWhenTheArtifactIsDeleted(t *testing.T) {
	f := setupTogether(t)
	post := answered(t, f, f.a)
	mustOK(t, f.Library.Delete(ctx, f.owner, f.art))
	for name, wait := range waits {
		if status, err := wait(f.Library, f.a, post); err != nil || status == librarydomain.QuestionOpen {
			t.Errorf("waiting on %s: %q, %v", name, status, err)
		}
	}
	eq(t, "the maker's inbox", inboxTexts(t, f, f.a), "yes")
}

func TestARemovedEditorGetsNothingFromADeletedArtifact(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	answered(t, f, f.ed)
	grants, err := f.Permission.Grants(ctx, f.owner)
	mustOK(t, err)
	mustOK(t, f.Permission.RemoveGrant(ctx, f.owner, grants.Grants[0].ID))
	mustOK(t, f.Library.Delete(ctx, f.owner, f.art))
	eq(t, "the removed editor's inbox", inboxTexts(t, f, f.ed), "")
}

// Acknowledging something later must not step over the answer.
func TestAnEditorGetsItsAnswerAfterUndo(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	answered(t, f, f.ed)
	own, err := f.Library.Show(ctx, f.ed, library.ShowInput{Title: "Notes", RetryID: "own", Attachments: note("mine")})
	mustOK(t, err)
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: own.PostID, Kind: librarydomain.ReplyNote, Text: "nice notes"})
	mustOK(t, err)
	mustOK(t, f.Library.Delete(ctx, f.owner, f.art))
	eq(t, "while it is deleted", inboxTexts(t, f, f.ed), "nice notes")
	f.pickUp(t, f.ed)
	eq(t, "after picking that up", inboxTexts(t, f, f.ed), "")
	mustOK(t, f.Library.Restore(ctx, f.owner, f.art))
	eq(t, "after Undo", inboxTexts(t, f, f.ed), "yes")
	f.pickUp(t, f.ed)
	eq(t, "after picking up both", inboxTexts(t, f, f.ed), "")
}

// Can view goes with the artifact, and without it the owner's setting would
// let the session edit: a delete between the two reads gives it nothing.
func TestADeleteWhileTheInboxReadsLiftsNoLimit(t *testing.T) {
	f := setupTogether(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	f.allowEdit(t, f.ed)
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	answered(t, f, f.ed)
	grants, err := f.Permission.Grants(ctx, f.owner)
	mustOK(t, err)
	mustOK(t, f.Permission.SetGrantEdit(ctx, f.owner, grants.Grants[0].ID, permission.GrantEditInput{}))
	store := &undoneStore{Store: f.Store.Library(), beforePolicy: func() { mustOK(t, f.Library.Delete(ctx, f.owner, f.art)) }}
	got, err := serviceWithStore(f.fixture, store).Responses(ctx, f.ed)
	mustOK(t, err)
	if len(got.Items) != 0 || store.beforePolicy != nil {
		t.Fatalf("the inbox of a session that can only view: %+v", got.Items)
	}
}
