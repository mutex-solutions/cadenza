package library_test

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// postFile posts one file to a new thread and returns the thread.
func (f *fixture) postFile(t *testing.T, ref media.FileRef) string {
	t.Helper()
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{NewThread: true, Title: "Report", RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	return out.ThreadID
}

func (f *fixture) sweep(t *testing.T) library.SweepResult {
	t.Helper()
	res, err := f.Library.Sweep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// Deleting an agent's artifact removes it at once; after the grace period
// its posts, replies and file uses go, and the file only it used goes from
// storage. A file another artifact uses stays.
func TestDeletedArtifactIsPurgedAfterGrace(t *testing.T) {
	f := setup(t)
	own := f.UploadAs(t, f.a, "only.html", media.TypeHTML, []byte("<p>only here</p>"))
	shared := f.UploadAs(t, f.a, "shared.html", media.TypeHTML, []byte("<p>shared</p>"))
	gone := f.postFile(t, own)
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: gone, Title: "v2", RetryID: "v2",
		Attachments: []library.AttachmentInput{{File: &shared}}}); err != nil {
		t.Fatal(err)
	}
	kept := f.postFile(t, shared)
	posts, _ := f.Store.Library().ListPosts(ctx, f.owner, gone)
	if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: posts[0].ID, Kind: librarydomain.ReplyNote, Text: "nice"}); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.Star(ctx, f.owner, gone); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.Delete(ctx, f.owner, gone); err != nil {
		t.Fatalf("deleting an agent's artifact: %v", err)
	}
	if res := f.sweep(t); res.Purged != 0 {
		t.Fatalf("purged within the grace period: %+v", res)
	}
	if _, ok := f.Blobs.Get(own.SHA256); !ok {
		t.Fatal("the file went before the grace period ended")
	}
	f.Clock.Advance(library.DeleteGrace)
	if res := f.sweep(t); res.Purged != 1 {
		t.Fatalf("sweep after the grace period: %+v", res)
	}
	expectPurged(t, f, gone, own.SHA256)
	if _, ok := f.Blobs.Get(shared.SHA256); !ok {
		t.Fatal("a file another artifact uses was removed")
	}
	if _, err := f.Store.Files().GetFile(ctx, f.owner, shared.SHA256); err != nil {
		t.Fatalf("the shared file's record: %v", err)
	}
	if p, _ := f.Store.Library().ListPosts(ctx, f.owner, kept); len(p) != 1 {
		t.Fatalf("the other artifact changed: %+v", p)
	}
	if res := f.sweep(t); res.Purged != 0 {
		t.Fatalf("a second sweep found more: %+v", res)
	}
}

func expectPurged(t *testing.T, f *fixture, id, sha string) {
	t.Helper()
	if p, _ := f.Store.Library().ListPosts(ctx, f.owner, id); len(p) != 0 {
		t.Fatalf("posts left: %+v", p)
	}
	if q, _ := f.Store.Library().ListQuestions(ctx, f.owner, id); len(q) != 0 {
		t.Fatalf("questions left: %+v", q)
	}
	if _, ok := f.Blobs.Get(sha); ok {
		t.Fatal("the file only the deleted artifact used is still stored")
	}
	if _, err := f.Store.Files().GetFile(ctx, f.owner, sha); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("its file record: %v", err)
	}
	if gone, _ := f.Store.Library().WasDeleted(ctx, f.owner, id); gone {
		t.Fatal("the deleted mark is left")
	}
}

// A held copy is frozen and keeps its files: purging the original
// after DeleteGrace must not remove a file the copy still refers to.
func TestDeletedArtifactKeepsFilesUsedByHeldCopy(t *testing.T) {
	f := setup(t)
	bao, _ := f.Person(t, "bao")
	f.Handle(t, f.owner, "owner")
	ref := f.Upload("plan.html", media.TypeHTML, []byte("<p>copy me</p>"))
	up, err := f.Library.Upload(ctx, f.owner, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{ref}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Sharing.Send(ctx, f.owner, up.ArtifactID, sharing.SendInput{To: "@bao"}); err != nil {
		t.Fatal(err)
	}
	items, err := f.Sharing.Shared(ctx, bao, "")
	if err != nil || len(items.Items) != 1 {
		t.Fatalf("shared %+v %v", items, err)
	}
	if _, err := f.Sharing.Decide(ctx, bao, items.Items[0].ID, sharingdomain.ShareAcceptOnce); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.Delete(ctx, f.owner, up.ArtifactID); err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(library.DeleteGrace)
	if res := f.sweep(t); res.Purged != 1 {
		t.Fatalf("sweep after grace: %+v", res)
	}
	if _, ok := f.Blobs.Get(ref.SHA256); !ok {
		t.Fatal("the shared copy's file was deleted with the original")
	}
	if _, err := f.Store.Files().GetFile(ctx, f.owner, ref.SHA256); err != nil {
		t.Fatalf("the copy's file record: %v", err)
	}
	if _, err := f.Sharing.SharedFile(ctx, bao, items.Items[0].ID, ref.SHA256); err != nil {
		t.Fatalf("the copy's file link: %v", err)
	}
}

// Retention deletes artifacts archived longer than the owner's setting,
// and nothing else.
func TestRetentionDeletesOldArchived(t *testing.T) {
	f := setup(t)
	if r, err := f.Library.Retention(ctx, f.owner); err != nil || r.ArchivedDays != 0 || r.GraceDays != library.DeleteGraceDays {
		t.Fatalf("default: %+v %v", r, err)
	}
	if _, err := f.Library.SetRetention(ctx, f.owner, 7); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("7 days is not a choice: %v", err)
	}
	old, active, recent := f.post(t, "old"), f.post(t, "active"), f.post(t, "recent")
	if err := f.Library.SetThreadStatus(ctx, f.owner, old, library.ThreadStatusInput{Status: librarydomain.ThreadArchived}); err != nil {
		t.Fatal(err)
	}
	if res := f.sweep(t); res.Expired != 0 {
		t.Fatalf("retention off deleted %+v", res)
	}
	if _, err := f.Library.SetRetention(ctx, f.owner, 30); err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(20 * 24 * time.Hour)
	if err := f.Library.SetThreadStatus(ctx, f.owner, recent, library.ThreadStatusInput{Status: librarydomain.ThreadArchived}); err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(10 * 24 * time.Hour)
	if res := f.sweep(t); res.Expired != 1 {
		t.Fatalf("sweep: %+v", res)
	}
	for id, want := range map[string]bool{old: true, active: false, recent: false} {
		if gone, _ := f.Store.Library().WasDeleted(ctx, f.owner, id); gone != want {
			t.Errorf("%s deleted = %v, want %v", id, gone, want)
		}
	}
}

// rearchiveStore unarchives and archives an artifact again right after the
// sweep listed it.
type rearchiveStore struct {
	library.Store
	after func()
}

func (s *rearchiveStore) ArchivedBefore(ctx context.Context, owner kernel.OwnerID, before time.Time, limit int) ([]string, error) {
	ids, err := s.Store.ArchivedBefore(ctx, owner, before, limit)
	s.after()
	return ids, err
}

// Archiving an artifact again starts its days anew, also while a sweep runs.
func TestRetentionKeepsAnArtifactArchivedAgainDuringTheSweep(t *testing.T) {
	f := setup(t)
	id := f.post(t, "plan")
	status := func(to string) {
		t.Helper()
		if err := f.Library.SetThreadStatus(ctx, f.owner, id, library.ThreadStatusInput{Status: to}); err != nil {
			t.Fatal(err)
		}
	}
	status(librarydomain.ThreadArchived)
	if _, err := f.Library.SetRetention(ctx, f.owner, 30); err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(30 * 24 * time.Hour)
	lib := library.NewService(library.Deps{
		Store: &rearchiveStore{Store: f.Store.Library(), after: func() {
			status(librarydomain.ThreadActive)
			status(librarydomain.ThreadArchived)
		}},
		Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus,
		Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL,
	})
	res, err := lib.Sweep(ctx)
	if err != nil || res.Expired != 0 {
		t.Fatalf("sweep: %+v %v, want nothing expired", res, err)
	}
	if gone, err := f.Store.Library().WasDeleted(ctx, f.owner, id); err != nil || gone {
		t.Fatalf("deleted = %v (%v), though it was archived just now", gone, err)
	}
}
