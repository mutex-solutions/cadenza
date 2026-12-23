package files

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// stuckStaged can't delete spare keys while stuck.
type stuckStaged struct {
	*fakeBlobs
	stuck bool
}

func (b *stuckStaged) DeleteStaged(ctx context.Context, id string) error {
	if b.stuck {
		return errors.New("down")
	}
	return b.fakeBlobs.DeleteStaged(ctx, id)
}

// uncheckedSvc is a service on a store that takes any bytes, holding
// another account's file under shaA.
func uncheckedSvc() (*Service, *memRepo, *stuckStaged, *kernel.FakeClock) {
	repo := &memRepo{recs: map[string]Record{"o_2" + shaA: {Owner: "o_2", SHA256: shaA, Size: 10}}}
	blobs := &stuckStaged{fakeBlobs: &fakeBlobs{objects: map[string]int64{shaA: 10}, anyHash: true}}
	clock := kernel.NewFakeClock(time.Now())
	return NewService(repo, blobs, clock), repo, blobs, clock
}

func prepareStaged(t *testing.T, s *Service, blobs *stuckStaged) {
	t.Helper()
	if _, err := s.PrepareUpload(context.Background(), "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatal(err)
	}
	blobs.putBytes(shaA, []byte("0123456789"))
	if len(blobs.staged) != 1 {
		t.Fatalf("%d spare keys, want the upload's one", len(blobs.staged))
	}
}

// An upload put at a spare key and never confirmed: the key goes when the
// upload expires. While storage refuses, the grant, the only record of the
// key, stays.
func TestExpireUploadsDeletesTheSpareKey(t *testing.T) {
	ctx := context.Background()
	s, repo, blobs, clock := uncheckedSvc()
	prepareStaged(t, s, blobs)
	if err := s.ExpireUploads(ctx); err != nil || len(blobs.staged) != 1 || len(repo.grants) != 1 {
		t.Fatalf("ended an upload in progress: %v", err)
	}
	clock.Advance(UploadGrantTTL + time.Second)
	blobs.stuck = true
	if err := s.ExpireUploads(ctx); err == nil || len(repo.grants) != 1 {
		t.Fatalf("lost track of the spare key: %v, %d grants", err, len(repo.grants))
	}
	blobs.stuck = false
	if err := s.ExpireUploads(ctx); err != nil || len(repo.grants) != 0 || len(blobs.staged) != 0 {
		t.Fatalf("left %d grants, %d spare keys: %v", len(repo.grants), len(blobs.staged), err)
	}
	if err := s.DropUnused(ctx, []string{shaA}); err != nil || blobs.objects[shaA] != 10 {
		t.Fatalf("deleted another account's file: %v", err)
	}
}

// Asking again for the same upload replaces the only record of the first
// spare key, so that key goes first.
func TestAReplacedUploadLeavesNoSpareKey(t *testing.T) {
	s, _, blobs, _ := uncheckedSvc()
	prepareStaged(t, s, blobs)
	prepareStaged(t, s, blobs)
}

// An expired upload asked for again between the list and its end keeps the
// new grant and its bytes.
func TestExpireUploadsKeepsARenewedUpload(t *testing.T) {
	ctx := context.Background()
	s, repo, blobs := newSvc()
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	old := ExpiredUpload{Owner: "o_1", SHA256: shaA, UploadID: "u_old"}
	if err := s.expireUpload(ctx, old); err != nil {
		t.Fatal(err)
	}
	if err := s.DropUnused(ctx, []string{shaA}); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx, "o_1", []media.FileRef{ref(shaA, 10)}); err != nil {
		t.Fatalf("the renewed upload was lost: %v", err)
	}
	if len(repo.pending) != 0 {
		t.Fatalf("still pending: %v", repo.pending)
	}
}

// The last holder lets go, and notes the file, just before the dropper
// clears the note because it saw that holder: the note comes back.
func TestDropUnusedKeepsTheNoteOfAFileLetGoMeanwhile(t *testing.T) {
	ctx := context.Background()
	s, repo, blobs := newSvc()
	blobs.objects[shaA] = 10
	repo.recs["o_1"+shaA] = Record{Owner: "o_1", SHA256: shaA, Size: 10}
	repo.pending = map[string]bool{shaA: true}
	repo.onClear = func() { delete(repo.recs, "o_1"+shaA) }
	if err := s.DropUnused(ctx, []string{shaA}); err != nil {
		t.Fatal(err)
	}
	if !repo.pending[shaA] {
		t.Fatal("nothing remembers the bytes any more")
	}
	if err := s.DropUnused(ctx, []string{shaA}); err != nil || len(repo.pending) != 0 || len(blobs.objects) != 0 {
		t.Fatalf("the next sweep left the file: %v %v %v", repo.pending, blobs.objects, err)
	}
}
