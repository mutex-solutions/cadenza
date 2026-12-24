package library_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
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

// dropFiles fails the delete of one sha and forwards the rest.
type dropFiles struct {
	*files.Service
	fail string
}

func (d *dropFiles) DropUnused(ctx context.Context, shas []string) error {
	for _, sha := range shas {
		if sha == d.fail {
			return errors.New("storage refused the delete")
		}
	}
	return d.Service.DropUnused(ctx, shas)
}

type failingSweep struct {
	f          *fixture
	lib        *library.Service
	log        *bytes.Buffer
	low, other string
}

func newFailingSweep(t *testing.T) *failingSweep {
	t.Helper()
	f := setup(t)
	refA := f.UploadAs(t, f.a, "a.html", media.TypeHTML, []byte("<p>a</p>"))
	refB := f.UploadAs(t, f.a, "b.html", media.TypeHTML, []byte("<p>b</p>"))
	low, other := refA.SHA256, refB.SHA256
	if other < low {
		low, other = other, low
	}
	for _, ref := range []media.FileRef{refA, refB} {
		if err := f.Library.Delete(ctx, f.owner, f.postFile(t, ref)); err != nil {
			t.Fatal(err)
		}
	}
	f.Clock.Advance(library.DeleteGrace)
	var logged bytes.Buffer
	lib := library.NewService(library.Deps{
		Store: f.Store.Library(), Files: &dropFiles{Service: f.Files, fail: low}, Templates: f.Catalog,
		Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission,
		Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL,
		Log: slog.New(slog.NewTextHandler(&logged, nil)),
	})
	return &failingSweep{f: f, lib: lib, log: &logged, low: low, other: other}
}

func (s *failingSweep) sweepExpectError(t *testing.T) library.SweepResult {
	t.Helper()
	res, err := s.lib.Sweep(ctx)
	if err == nil {
		t.Fatal("the failed pending deletion must be reported")
	}
	return res
}

func (s *failingSweep) assertBlob(t *testing.T, sha string, want bool) {
	t.Helper()
	if _, ok := s.f.Blobs.Get(sha); ok != want {
		t.Fatalf("blob %s present = %v, want %v", sha, ok, want)
	}
}

func (s *failingSweep) assertPending(t *testing.T, want ...string) {
	t.Helper()
	pending, err := s.f.Store.Library().PendingFiles(ctx, 10)
	if err != nil || !slices.Equal(pending, want) {
		t.Fatalf("pending deletions: got %v, want %v (%v)", pending, want, err)
	}
}

// A failing pending deletion is logged and retried without clearing other
// pending files or hiding the error.
func TestSweepContinuesPastFailingPendingFile(t *testing.T) {
	s := newFailingSweep(t)
	s.sweepExpectError(t)
	s.assertBlob(t, s.low, true)
	s.assertBlob(t, s.other, false)
	s.assertPending(t, s.low)
	if text := s.log.String(); !strings.Contains(text, "pending file deletion failed") || !strings.Contains(text, s.low) {
		t.Fatalf("the failed pending deletion was not logged: %q", text)
	}
}

// While an earlier pending deletion keeps failing, a later artifact's purge
// still runs.
func TestSweepContinuesPastFailingPendingFileIntoLaterPurge(t *testing.T) {
	s := newFailingSweep(t)
	s.sweepExpectError(t)
	f := s.f
	f.Clock.Advance(time.Second)
	refC := f.UploadAs(t, f.a, "c.html", media.TypeHTML, []byte("<p>c</p>"))
	goneC := f.postFile(t, refC)
	if err := f.Library.Delete(ctx, f.owner, goneC); err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(library.DeleteGrace)
	if res := s.sweepExpectError(t); res.Purged != 1 {
		t.Fatalf("later purge was blocked: %+v", res)
	}
	if posts, _ := f.Store.Library().ListPosts(ctx, f.owner, goneC); len(posts) != 0 {
		t.Fatalf("later artifact was not purged: %+v", posts)
	}
	s.assertBlob(t, refC.SHA256, false)
	s.assertPending(t, s.low)
}

func TestSweepDrainsMoreThanOnePendingBatch(t *testing.T) {
	f := setup(t)
	for i := range 101 {
		sha := fmt.Sprintf("%064x", i)
		f.Blobs.Put(sha, []byte("pending"))
		if err := f.Store.Files().MarkDeletion(ctx, sha); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.Library.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if pending, err := f.Store.Library().PendingFiles(ctx, 1); err != nil || len(pending) != 0 {
		t.Fatalf("pending after one sweep: %v (%v)", pending, err)
	}
}

func TestSweepStopsRetryingWhenPendingDeletionsCannotProgress(t *testing.T) {
	refused := errors.New("storage refused the delete")
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"all refused", refused, 2},
		{"first times out", context.DeadlineExceeded, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			for i := range 2 {
				if err := f.Store.Files().MarkDeletion(ctx, fmt.Sprintf("%064x", i)); err != nil {
					t.Fatal(err)
				}
			}
			dropper := &blockedPendingDeletes{Service: f.Files, err: tc.err}
			lib := library.NewService(library.Deps{
				Store: f.Store.Library(), Files: dropper, Templates: f.Catalog,
				Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission,
				Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL,
			})
			_, err := lib.Sweep(ctx)
			if !errors.Is(err, tc.err) || dropper.attempts != tc.want {
				t.Fatalf("sweep attempted %d deletes, want %d, and returned %v, want %v", dropper.attempts, tc.want, err, tc.err)
			}
		})
	}
}

type blockedPendingDeletes struct {
	*files.Service
	err      error
	attempts int
}

func (d *blockedPendingDeletes) DropUnused(context.Context, []string) error {
	d.attempts++
	if d.attempts > 2 {
		// Make a missing no-progress guard fail instead of hanging the suite.
		return context.DeadlineExceeded
	}
	return d.err
}
