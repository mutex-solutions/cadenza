package files

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Two people send the owner a file at once. Each has theirs on record, so only
// the owner's room counts, and it takes one of them: the room is the first
// one's until their change is stored.
func TestConfirmForHoldsTheOwnersRoom(t *testing.T) {
	s, repo, blobs := newSvc()
	s.UseQuota(&quotaRepo{repo: repo, max: 25})
	for who, sha := range map[kernel.OwnerID]string{"o_mai": shaA, "o_khoa": shaB} {
		uploadAs(t, s, blobs, who, ref(sha, 20))
		if err := s.Confirm(t.Context(), who, []media.FileRef{ref(sha, 20)}); err != nil {
			t.Fatal(err)
		}
	}
	other := make(chan error, 1)
	err := s.ConfirmFor(t.Context(), "o_mai", "o_1", []media.FileRef{ref(shaA, 20)}, func(record RecordFiles) error {
		room := &s.quotaLocks.stripes[s.quotaLocks.stripe("o_1")]
		if room.TryLock() {
			room.Unlock()
			t.Error("another send may take the room that was just checked")
		}
		go func() {
			other <- s.ConfirmFor(context.Background(), "o_khoa", "o_1", []media.FileRef{ref(shaB, 20)}, keep(repo))
		}()
		return record(context.Background(), repo)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-other; !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("both fit: %v", err)
	}
}
