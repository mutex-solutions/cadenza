package files

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

func TestDropUnusedRechecksHoldersAndContinuesPastRefusedDelete(t *testing.T) {
	ctx := context.Background()
	const refused, reused, unused = "refused", "reused", "unused"
	repo := &memRepo{}
	refusal := errors.New("store refused the delete")
	blobs := &deleteHookBlobs{
		fakeBlobs: &fakeBlobs{objects: map[string]int64{refused: 1, reused: 1, unused: 1}},
		onDelete: func(ctx context.Context, sha string) error {
			if sha != refused {
				return nil
			}
			return errors.Join(repo.SaveFile(ctx, &Record{Owner: "another-account", SHA256: reused, Size: 1}), refusal)
		},
	}
	if err := NewDropper(repo, blobs).DropUnused(ctx, []string{refused, reused, unused}); !errors.Is(err, refusal) {
		t.Fatalf("DropUnused returned %v; want the refusal", err)
	}
	if _, ok := blobs.objects[reused]; !ok {
		t.Error("a file adopted after marking was deleted")
	}
	if _, ok := blobs.objects[unused]; ok {
		t.Error("a refused deletion blocked the next unused file")
	}
}

func droppable(shas ...string) (*memRepo, *fakeBlobs) {
	b := &fakeBlobs{objects: map[string]int64{}}
	for _, sha := range shas {
		b.objects[sha] = 1
	}
	return &memRepo{}, b
}

// A file without a record that something stored names keeps its bytes; one
// search serves all files of a call.
func TestDropUnusedKeepsWhatIsStillNamed(t *testing.T) {
	repo, blobs := droppable("named", "a", "b")
	searches := 0
	repo.named, repo.search = map[string]bool{"named": true}, func() error { searches++; return nil }
	if err := NewDropper(repo, blobs).DropUnused(context.Background(), []string{"a", "named", "b"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := blobs.objects["named"]; !ok || len(blobs.objects) != 1 {
		t.Errorf("stored after the drop: %v, want only the named file", blobs.objects)
	}
	if searches != 1 {
		t.Errorf("%d searches for three files, want one", searches)
	}
}

// Without a complete search nothing is deleted, and the files stay marked for
// the next sweep.
func TestDropUnusedKeepsAllWhenTheSearchFails(t *testing.T) {
	repo, blobs := droppable("a", "b")
	broken := errors.New("database went away")
	repo.search = func() error { return broken }
	if err := NewDropper(repo, blobs).DropUnused(context.Background(), []string{"a", "b"}); !errors.Is(err, broken) {
		t.Fatalf("DropUnused returned %v, want the search's error", err)
	}
	if len(blobs.objects) != 2 || !repo.pending["a"] || !repo.pending["b"] {
		t.Errorf("stored %v, marked %v, want both files in both", blobs.objects, repo.pending)
	}
}

// What an import stores while the search runs may not be in what it found: the
// files wait for the next search.
func TestDropUnusedWaitsWhenAnImportEndsMeanwhile(t *testing.T) {
	ctx := context.Background()
	repo, blobs := droppable("a")
	d := NewDropper(repo, blobs)
	repo.search = func() error { d.LockFiles([]string{"a"})(); return nil }
	if err := d.DropUnused(ctx, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := blobs.objects["a"]; !ok || !repo.pending["a"] {
		t.Fatal("the file was deleted by a search older than the import, or lost its mark")
	}
	repo.search = nil
	if err := d.DropUnused(ctx, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if len(blobs.objects) != 0 || repo.pending["a"] {
		t.Error("the next drop left the unused file")
	}
}

type deleteHookBlobs struct {
	*fakeBlobs
	onDelete func(context.Context, string) error
}

func (b *deleteHookBlobs) Delete(ctx context.Context, sha string) error {
	if err := b.onDelete(ctx, sha); err != nil {
		return err
	}
	return b.fakeBlobs.Delete(ctx, sha)
}

func TestEarlierDirectUploadRespectsImportPin(t *testing.T) {
	s, repo, b := newSvc()
	b.anyHash = true
	r := ref(hashOf([]byte("page")), 4)
	g := Grant{Size: r.Size, UploadID: "earlier"}
	if err := repo.GrantUpload(t.Context(), "o_1", r.SHA256, g, s.clock.Now(), s.clock.Now().Add(-UploadGrantTTL)); err != nil {
		t.Fatal(err)
	}
	b.lastUpload = map[string]string{r.SHA256: g.UploadID}
	b.putBytes(r.SHA256, []byte("old!"))
	defer s.dropper.LockFiles([]string{r.SHA256})()
	if err := s.Confirm(t.Context(), "o_1", []media.FileRef{r}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unexpected confirmation: %v", err)
	}
	if _, ok := b.objects[r.SHA256]; !ok {
		t.Fatal("deleted a pinned file")
	}
}

// The store pauses after the final grant check but before removing the
// object. Let the upload run until it finishes or is waiting on cleanup.
func TestGrantDuringDelete(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, repo, b := newSvc()
		r := ref(shaA, 10)
		b.put(shaA, r.Size)
		done := make(chan error, 1)
		s.UseDropper(NewDropper(repo, &deleteHookBlobs{fakeBlobs: b, onDelete: func(ctx context.Context, sha string) error {
			go func() {
				_, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{r})
				if err == nil {
					b.put(sha, r.Size)
				}
				done <- err
			}()
			synctest.Wait()
			return nil
		}}))
		if err := s.DropWritten(t.Context(), []string{shaA}); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if err := s.Confirm(t.Context(), "o_1", []media.FileRef{r}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRefusedDrawingDuringImportWaitsForSweep(t *testing.T) {
	s, repo, b := newSvc()
	data := []byte("drawing")
	r := ref(hashOf(data), int64(len(data)))
	hashes := []string{r.SHA256}
	release := s.LockFiles(hashes)
	refusal := errors.New("refused")
	err := s.WriteGenerated(t.Context(), "o_1", r, data, func(RecordFiles) error { return refusal })
	release()
	if !errors.Is(err, refusal) || !repo.pending[r.SHA256] || len(b.objects) != 1 {
		t.Fatalf("rollback: %v, %d marks, %d objects", err, len(repo.pending), len(b.objects))
	}
	if err := s.DropUnused(t.Context(), hashes); err != nil || len(b.objects) != 0 {
		t.Fatalf("sweep: %v, %d objects", err, len(b.objects))
	}
}
