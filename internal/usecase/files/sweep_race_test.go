package files

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// racingRepo starts an upload's confirm while a sweep marks the bytes,
// and gives it a moment to finish first, as an unlucky schedule would.
type racingRepo struct {
	*memRepo
	during func()
}

func (r *racingRepo) MarkDeletion(ctx context.Context, sha string) error {
	if r.during != nil {
		during := r.during
		r.during = nil
		during()
	}
	return r.memRepo.MarkDeletion(ctx, sha)
}

func TestASweepNeverLeavesAnUploadWithoutBytes(t *testing.T) {
	testSweepRace(t, (*Service).Confirm)
}

// Adopting bytes that are already stored, as a copy does, is held to the same.
func TestASweepNeverLeavesAnAdoptedFileWithoutBytes(t *testing.T) {
	testSweepRace(t, (*Service).Adopt)
}

func testSweepRace(t *testing.T, record func(*Service, context.Context, kernel.OwnerID, []media.FileRef) error) {
	ctx := context.Background()
	repo := &racingRepo{memRepo: &memRepo{recs: map[string]Record{}}}
	blobs := &fakeBlobs{objects: map[string]int64{}}
	s := NewService(repo, blobs, kernel.NewFakeClock(time.Now()))
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	confirmed := make(chan error, 1)
	repo.during = func() {
		go func() { confirmed <- record(s, ctx, "o_1", []media.FileRef{ref(shaA, 10)}) }()
		select {
		case err := <-confirmed:
			confirmed <- err // finished inside the sweep's window
		case <-time.After(50 * time.Millisecond):
		}
	}
	if err := s.DropUnused(ctx, []string{shaA}); err != nil {
		t.Fatal(err)
	}
	err := <-confirmed
	if _, stillThere := blobs.objects[shaA]; err == nil && !stillThere {
		t.Fatal("the upload was recorded while its bytes were deleted")
	}
}
