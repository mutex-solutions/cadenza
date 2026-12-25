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
	pending, err := f.Store.Library().PendingFiles(ctx, "", 10)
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
	if pending, err := f.Store.Library().PendingFiles(ctx, "", 10); err != nil || len(pending) != 0 {
		t.Fatalf("pending deletions after retry: %v %v", pending, err)
	}
}

// dropFiles fails the delete of one sha and forwards the rest.
type dropFiles struct {
	*files.Service
	fail string
}

func (d *dropFiles) DropEach(ctx context.Context, shas []string, tried func(string, error) bool) error {
	return dropEach(shas, tried, func(sha string) error {
		if sha == d.fail {
			return errors.New("storage refused the delete")
		}
		return d.DropUnused(ctx, []string{sha})
	})
}

// dropEach is files.Service.DropEach with drop for each file.
func dropEach(shas []string, tried func(string, error) bool, drop func(sha string) error) error {
	for _, sha := range shas {
		if !tried(sha, drop(sha)) {
			break
		}
	}
	return nil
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
	pending, err := s.f.Store.Library().PendingFiles(ctx, "", 10)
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
	if pending, err := f.Store.Library().PendingFiles(ctx, "", 1); err != nil || len(pending) != 0 {
		t.Fatalf("pending after one sweep: %v (%v)", pending, err)
	}
}

func TestSweepContinuesAfterOneTimedOutPendingFile(t *testing.T) {
	first := pendingHash(0)
	f, lib, dropper := pendingSweep(t, 50, map[string]error{first: context.DeadlineExceeded})
	if _, err := lib.Sweep(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("sweep error = %v, want a timeout", err)
	}
	pending, err := f.Store.Library().PendingFiles(ctx, "", 50)
	if err != nil || !slices.Equal(pending, []string{first}) {
		t.Fatalf("pending after one timed-out file = %v, want just %s (%v)", pending, first, err)
	}
	if len(dropper.attempts) != 50 {
		t.Fatalf("attempted %d distinct deletes, want 50", len(dropper.attempts))
	}
}

// Files whose deletes keep timing out don't keep the ones after them waiting:
// each sweep goes on where the last one stopped, and comes back to them.
func TestSweepGoesOnAfterTheFilesThatTimedOut(t *testing.T) {
	slow := context.DeadlineExceeded
	failures := map[string]error{pendingHash(0): slow, pendingHash(1): slow}
	f, lib, dropper := pendingSweep(t, 3, failures)
	for range 2 {
		if _, err := lib.Sweep(ctx); !errors.Is(err, slow) {
			t.Fatalf("sweep error = %v, want a timeout", err)
		}
	}
	if n := dropper.attempts[pendingHash(2)]; n != 1 {
		t.Fatalf("the file after two slow ones was tried %d times in two sweeps, want once", n)
	}
	if n := dropper.attempts[pendingHash(0)]; n != 2 {
		t.Fatalf("the first slow file was tried %d times in two sweeps, want in each", n)
	}
	clear(failures)
	if _, err := lib.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if pending, err := f.Store.Library().PendingFiles(ctx, "", 10); err != nil || len(pending) != 0 {
		t.Fatalf("pending once storage is well again: %v (%v)", pending, err)
	}
}

func TestSweepDoesNotRetryRefusalsInTheNextBatch(t *testing.T) {
	refused := errors.New("storage refused the delete")
	first, second, nextBatch := pendingHash(0), pendingHash(1), pendingHash(100)
	f, lib, dropper := pendingSweep(t, 101, map[string]error{first: refused, second: refused})
	if _, err := lib.Sweep(ctx); !errors.Is(err, refused) {
		t.Fatalf("sweep error = %v, want a refusal", err)
	}
	for sha, attempts := range dropper.attempts {
		if attempts != 1 {
			t.Errorf("delete %s was tried %d times in one sweep", sha, attempts)
		}
	}
	pending, err := f.Store.Library().PendingFiles(ctx, "", 101)
	if err != nil || !slices.Equal(pending, []string{first, second, nextBatch}) {
		t.Fatalf("pending after the first batch had refusals = %v, want the two refusals and %s (%v)", pending, nextBatch, err)
	}
}

func pendingHash(i int) string { return fmt.Sprintf("%064x", i) }

func pendingSweep(t *testing.T, count int, failures map[string]error) (*fixture, *library.Service, *pendingDeleteProbe) {
	t.Helper()
	f := setup(t)
	for i := range count {
		sha := pendingHash(i)
		f.Blobs.Put(sha, []byte("pending"))
		if err := f.Store.Files().MarkDeletion(ctx, sha); err != nil {
			t.Fatal(err)
		}
	}
	dropper := &pendingDeleteProbe{Service: f.Files, failures: failures, attempts: map[string]int{}}
	lib := library.NewService(library.Deps{
		Store: f.Store.Library(), Files: dropper, Templates: f.Catalog,
		Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission,
		Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL,
	})
	return f, lib, dropper
}

type pendingDeleteProbe struct {
	*files.Service
	failures map[string]error
	attempts map[string]int
	calls    int
}

func (d *pendingDeleteProbe) DropEach(ctx context.Context, shas []string, tried func(string, error) bool) error {
	d.calls++
	return dropEach(shas, tried, func(sha string) error {
		d.attempts[sha]++
		if err := d.failures[sha]; err != nil {
			return err
		}
		return d.DropUnused(ctx, []string{sha})
	})
}

// Each call searches everything stored, so a sweep makes one for the files of
// all artifacts it purges.
func TestSweepDropsTheFilesOfAllPurgesTogether(t *testing.T) {
	f, lib, dropper := pendingSweep(t, 0, nil)
	for _, name := range []string{"a", "b", "c"} {
		ref := f.UploadAs(t, f.a, name+".html", media.TypeHTML, []byte("<p>"+name+"</p>"))
		if err := f.Library.Delete(ctx, f.owner, f.postFile(t, ref)); err != nil {
			t.Fatal(err)
		}
	}
	f.Clock.Advance(library.DeleteGrace)
	res, err := lib.Sweep(ctx)
	if err != nil || res.Purged != 3 {
		t.Fatalf("sweep did %+v, %v, want 3 purged", res, err)
	}
	if dropper.calls != 1 || len(dropper.attempts) != 3 {
		t.Fatalf("%d files dropped in %d calls, want 3 in one", len(dropper.attempts), dropper.calls)
	}
}

// brokenSearch is a file repo that can't look for the uses of files.
type brokenSearch struct {
	files.Repo
	err error
}

func (r brokenSearch) FilesNamed(context.Context, []string) (map[string]bool, error) {
	return nil, r.err
}

// A failed search is one failure, however many files wait for it.
func TestSweepSaysOnceThatTheSearchFailed(t *testing.T) {
	f := setup(t)
	for i := range 3 {
		if err := f.Store.Files().MarkDeletion(ctx, fmt.Sprintf("%064x", i)); err != nil {
			t.Fatal(err)
		}
	}
	var logged bytes.Buffer
	broken := errors.New("a table can't be read")
	lib := library.NewService(library.Deps{
		Store: f.Store.Library(), Files: files.NewService(brokenSearch{f.Store.Files(), broken}, f.Blobs, f.Clock), Templates: f.Catalog,
		Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission,
		Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL, Log: slog.New(slog.NewTextHandler(&logged, nil)),
	})
	_, err := lib.Sweep(ctx)
	if !errors.Is(err, broken) || strings.Count(err.Error(), broken.Error()) != 1 {
		t.Errorf("the sweep returned %v, want the search's error once", err)
	}
	if text := logged.String(); strings.Count(text, "\n") != 1 || !strings.Contains(text, "files=3") {
		t.Errorf("logged:\n%swant one line that says 3 files wait", text)
	}
}

func TestSweepStopsRetryingWhenPendingDeletionsCannotProgress(t *testing.T) {
	refused := errors.New("storage refused the delete")
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"all refused", refused, 3},
		{"second timeout stops the batch", context.DeadlineExceeded, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			for i := range 3 {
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

func (d *blockedPendingDeletes) DropEach(_ context.Context, shas []string, tried func(string, error) bool) error {
	return dropEach(shas, tried, func(string) error {
		d.attempts++
		if d.attempts > 3 {
			// Make a missing stop-on-error guard fail instead of hanging the suite.
			return context.DeadlineExceeded
		}
		return d.err
	})
}
