package library_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// When storage refuses to delete a purged file's bytes, the database
// purge still stands but the file stays recorded as pending garbage and a
// later sweep retries the delete.
func TestSweepRetriesFailedBlobDeletion(t *testing.T) {
	f := setup(t)
	own := f.UploadAs(t, f.a, "only.html", media.TypeHTML, []byte("<p>only here</p>"))
	gone := f.postFile(t, own)
	if err := f.Library.Delete(ctx, f.owner, gone); err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(library.DeleteGrace)
	f.Blobs.Down = true
	if _, err := f.Library.Sweep(ctx); err == nil {
		t.Fatal("a failed blob deletion must be reported")
	}
	if _, ok := f.Blobs.Get(own.SHA256); !ok {
		t.Fatal("the blob vanished before storage accepted the delete")
	}
	if posts, _ := f.Store.Library().ListPosts(ctx, f.owner, gone); len(posts) != 0 {
		t.Fatalf("database rows should still be purged: %+v", posts)
	}
	if _, err := f.Store.Files().GetFile(ctx, f.owner, own.SHA256); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the file record should be forgotten: %v", err)
	}
	pending, err := f.Store.Library().PendingFiles(ctx, 10)
	if err != nil || !slices.Contains(pending, own.SHA256) {
		t.Fatalf("pending deletions after failure: %v %v", pending, err)
	}
	f.Blobs.Down = false
	if _, err := f.Library.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.Blobs.Get(own.SHA256); ok {
		t.Fatal("the pending blob delete was not retried")
	}
	if pending, err := f.Store.Library().PendingFiles(ctx, 10); err != nil || len(pending) != 0 {
		t.Fatalf("pending deletions after retry: %v %v", pending, err)
	}
}
