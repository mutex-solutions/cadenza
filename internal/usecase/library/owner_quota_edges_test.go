package library_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// uploaded is a picture whose bytes bob has put, but which no artifact has.
func uploaded(t *testing.T, f *fixture, bob kernel.OwnerID, c, words string) media.FileRef {
	t.Helper()
	file := media.FileRef{SHA256: strings.Repeat(c, 64), Size: int64(len(words)), Type: media.TypePNG, Name: c + ".png"}
	_, err := f.Files.PrepareUpload(ctx, bob, []media.FileRef{file})
	mustOK(t, err)
	f.Blobs.Put(file.SHA256, []byte(words))
	return file
}

func wantRefused(t *testing.T, err error, what string) {
	t.Helper()
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "artifact limit reached:") {
		t.Fatalf("%s over the limit: %v", what, err)
	}
}

// What the artifact limit refuses leaves nothing behind: its files must not
// count to the storage limit, as the person has nothing to delete.
func TestWhatTheArtifactLimitRefusesTakesNoStorage(t *testing.T) {
	f := setup(t)
	bob := limitedOwner(t, f, 1)
	_, err := f.Library.Import(ctx, bob, library.Imported{Title: "One", Body: "first"})
	mustOK(t, err)
	files := []media.FileRef{uploaded(t, f, bob, "a", "a large picture")}
	_, err = f.Library.Upload(ctx, bob, library.UploadArtifactInput{Title: "Plan", Files: files})
	wantRefused(t, err, "an upload")
	_, err = f.Library.SaveDraft(ctx, bob, library.DraftInput{Title: "Note", Files: files})
	wantRefused(t, err, "a note with a picture")
	_, err = f.Library.Import(ctx, bob, library.Imported{Title: "Opened", Files: files})
	wantRefused(t, err, "a .cadenza file")
	u, err := f.Accounts.Usage(ctx, bob)
	mustOK(t, err)
	if u.Artifacts != 1 || u.Bytes != 0 {
		t.Fatalf("after the refusals the account has %d artifacts and %d bytes, want 1 and 0", u.Artifacts, u.Bytes)
	}
}

// The same for an agent's post.
func TestAPostTheArtifactLimitRefusesTakesNoStorage(t *testing.T) {
	f := setup(t)
	bob := limitedOwner(t, f, 1)
	_, err := f.Library.Import(ctx, bob, library.Imported{Title: "One", Body: "first"})
	mustOK(t, err)
	a := agentOf(t, f, bob)
	ref := media.FileRef{SHA256: strings.Repeat("b", 64), Size: 4, Type: media.TypePNG, Name: "b.png"}
	_, err = f.Files.PrepareAgentUpload(ctx, bob, a.SessionID, []media.FileRef{ref})
	mustOK(t, err)
	f.Blobs.Put(ref.SHA256, []byte("plan"))
	_, err = f.Library.Show(ctx, a, library.ShowInput{Title: "Post", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	wantRefused(t, err, "a post")
	u, err := f.Accounts.Usage(ctx, bob)
	mustOK(t, err)
	if u.Bytes != 0 {
		t.Fatalf("a refused post took %d bytes", u.Bytes)
	}
}

// agentOf is an agent session on a machine of the owner's.
func agentOf(t *testing.T, f *fixture, owner kernel.OwnerID) library.Actor {
	t.Helper()
	start, err := f.Access.PairStart(ctx, "vm-2", access.PairOrigin{Private: true, Addr: "192.168.1.21"})
	mustOK(t, err)
	_, err = f.Access.PairApprove(ctx, owner, start.Code, "vm-2")
	mustOK(t, err)
	poll, err := f.Access.PairPoll(ctx, start.PairID, start.Secret)
	mustOK(t, err)
	_, a := f.Session(t, poll.MachineKey, "session-bob")
	return a
}

// A note that was begun has its place: nothing else takes it, and the note
// becomes an artifact within the limit.
func TestABegunNoteKeepsItsPlace(t *testing.T) {
	for name, live := range map[string]bool{"kept by the server": true, "private draft": false} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			bob := limitedOwner(t, f, 1)
			d, err := f.Library.SaveDraft(ctx, bob, library.DraftInput{Title: "One", Body: "first", Live: live})
			mustOK(t, err)
			_, err = f.Library.Import(ctx, bob, library.Imported{Title: "Two", Body: "more"})
			wantRefused(t, err, "a .cadenza file")
			_, err = f.Library.Show(ctx, agentOf(t, f, bob), library.ShowInput{Title: "Post", RetryID: "r1",
				Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"words"}`)}}})
			wantRefused(t, err, "a post")
			_, err = f.Library.PublishDraft(ctx, bob, library.PublishDraftInput{ID: d.ID, Revision: d.Revision, Keep: live})
			mustOK(t, err)
			if n, err := f.Store.Library().CountThreads(ctx, bob); err != nil || n != 1 {
				t.Fatalf("%d artifacts on a limit of one: %v", n, err)
			}
		})
	}
}

// An app from before 0.3.2 can only show an error and lose the words when the
// draft it saves to was published elsewhere. They become a private draft, also
// at the limit; making that an artifact needs a place.
func TestAnOlderAppsLastWordsAreKeptAtTheLimit(t *testing.T) {
	f := setup(t)
	bob := limitedOwner(t, f, 1)
	d, err := f.Library.SaveDraft(ctx, bob, library.DraftInput{Title: "One", Body: "first"})
	mustOK(t, err)
	pub, err := f.Library.PublishDraft(ctx, bob, library.PublishDraftInput{ID: d.ID, Revision: d.Revision})
	mustOK(t, err)
	last, err := f.Library.SaveDraft(ctx, bob, library.DraftInput{ID: d.ID, Title: "One", Body: "last words"})
	if err != nil {
		t.Fatalf("the older app's words: %v", err)
	}
	_, err = f.Library.PublishDraft(ctx, bob, library.PublishDraftInput{ID: last.ID, Revision: last.Revision})
	wantRefused(t, err, "publishing them")

	// A newer app goes on in it: its words are saved, and the server doesn't
	// make it a canvas by itself.
	more, err := f.Library.SaveDraft(ctx, bob, library.DraftInput{ID: last.ID, Title: "One", Body: "even more", Revision: &last.Revision, Live: true})
	if err != nil {
		t.Fatalf("writing on in them: %v", err)
	}
	_, err = f.Library.PublishDraft(ctx, bob, library.PublishDraftInput{ID: last.ID, Revision: more.Revision, Keep: true})
	wantRefused(t, err, "keeping them")
	f.Clock.Advance(library.KeepAfter * 2)
	_, err = f.Library.KeepResting(ctx)
	mustOK(t, err)
	if got, err := f.Library.Draft(ctx, bob, last.ID); err != nil || got.Body != "even more" {
		t.Fatalf("the words: %+v %v", got, err)
	}
	if n, err := f.Store.Library().CountThreads(ctx, bob); err != nil || n != 1 {
		t.Fatalf("%d artifacts on a limit of one: %v", n, err)
	}

	// With room again, the next save goes live and is kept.
	mustOK(t, f.Library.Delete(ctx, bob, pub.ArtifactID))
	again, err := f.Library.SaveDraft(ctx, bob, library.DraftInput{ID: last.ID, Title: "One", Body: "at last", Revision: &more.Revision, Live: true})
	mustOK(t, err)
	_, err = f.Library.PublishDraft(ctx, bob, library.PublishDraftInput{ID: last.ID, Revision: again.Revision, Keep: true})
	mustOK(t, err)
}

// The first save of a note whose answer was lost comes again. The app looks
// for its text on a conflict only, so a limit the first try filled must not
// hide that.
func TestARepeatedFirstSaveIsAConflictAlsoAtTheLimit(t *testing.T) {
	f := setup(t)
	bob := limitedOwner(t, f, 1)
	in := library.DraftInput{NewID: kernel.NewID("d"), Title: "One", Files: []media.FileRef{uploaded(t, f, bob, "a", "plan")}}
	_, err := f.Library.SaveDraft(ctx, bob, in)
	mustOK(t, err)
	if _, err = f.Library.SaveDraft(ctx, bob, in); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("the same first save again: %v, want a conflict", err)
	}
}

// lateRepo is a transaction that doesn't see an upload made at the same moment
// until it holds the account's lock, as on Postgres.
type lateRepo struct {
	library.Repo
	locked bool
}

func (r *lateRepo) LockOwner(ctx context.Context, o kernel.OwnerID) error {
	r.locked = true
	return r.Repo.LockOwner(ctx, o)
}

func (r *lateRepo) GetPostByRetry(ctx context.Context, o kernel.OwnerID, session, key string, prior ...string) (*library.Post, error) {
	if !r.locked {
		return nil, kernel.NotFound("not committed yet")
	}
	return r.Repo.GetPostByRetry(ctx, o, session, key, prior...)
}

type lateUploads struct{ library.Store }

func (s lateUploads) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(&lateRepo{Repo: r}) })
}

// Two tries of one upload at once, for the last place: both get the artifact.
func TestARepeatedUploadGetsItsArtifactAlsoAtTheLimit(t *testing.T) {
	f := setup(t)
	bob := limitedOwner(t, f, 1)
	in := library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{uploaded(t, f, bob, "a", "plan")}, RetryID: "once"}
	first, err := f.Library.Upload(ctx, bob, in)
	mustOK(t, err)
	lib := library.NewService(library.Deps{Store: lateUploads{f.Store.Library()}, Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	if got, err := lib.Upload(ctx, bob, in); err != nil || got.ArtifactID != first.ArtifactID {
		t.Fatalf("the same upload again: %+v %v, want %s", got, err, first.ArtifactID)
	}
}
