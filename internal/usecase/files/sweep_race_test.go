package files

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// racingBlobs starts an upload's confirm while a sweep deletes the bytes,
// and gives it a moment to finish first, as an unlucky schedule would.
type racingBlobs struct {
	*fakeBlobs
	during func()
}

func (r *racingBlobs) Delete(ctx context.Context, sha string) error {
	if r.during != nil {
		r.during()
	}
	return r.fakeBlobs.Delete(ctx, sha)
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
	repo := &memRepo{recs: map[string]Record{}}
	blobs := &racingBlobs{fakeBlobs: &fakeBlobs{objects: map[string]int64{}}}
	s := NewService(repo, blobs, kernel.NewFakeClock(time.Now()))
	uploadAs(t, s, blobs.fakeBlobs, "o_1", ref(shaA, 10))
	confirmed := make(chan error, 1)
	blobs.during = func() {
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
