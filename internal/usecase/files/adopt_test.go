package files

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Files the server wrote are charged when they are recorded, all or none. One
// already on record costs nothing again.
func TestAdoptedFilesStayWithinTheLimit(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	s.UseQuota(&quotaRepo{repo: repo, max: 25})
	a, b := ref(shaA, 10), ref(shaB, 20)
	blobs.put(shaA, 10)
	blobs.put(shaB, 20)
	if err := s.Adopt(ctx, "o_1", []media.FileRef{a, b}); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("30 bytes on a limit of 25: %v", err)
	}
	if len(repo.recs) != 0 {
		t.Errorf("refused, %d files are on record", len(repo.recs))
	}
	if err := s.Adopt(ctx, "o_1", []media.FileRef{b, {SHA256: shaB}}); err != nil {
		t.Fatalf("a file named twice counts once: %v", err)
	}
	if err := s.Adopt(ctx, "o_1", []media.FileRef{b}); err != nil {
		t.Errorf("a file on record: %v", err)
	}
}

// The text a change stores beside its files takes room, also when every file is
// on record already.
func TestTextBesideAdoptedFilesStaysWithinTheLimit(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	s.UseQuota(&quotaRepo{repo: repo, max: 25})
	a := ref(shaA, 10)
	blobs.put(shaA, 10)
	stored := 0
	with := func(text int64) error {
		return s.AdoptWith(ctx, "o_1", []media.FileRef{a}, text, func(record RecordFiles) error {
			stored++
			return record(ctx, repo)
		})
	}
	if err := with(16); !kernel.Is(err, kernel.KindForbidden) || stored != 0 {
		t.Errorf("10 and 16 bytes on a limit of 25: %v, stored %d times", err, stored)
	}
	if err := with(15); err != nil {
		t.Errorf("10 and 15 bytes: %v", err)
	}
	if err := with(16); !kernel.Is(err, kernel.KindForbidden) || stored != 1 {
		t.Errorf("16 more with the file on record: %v, stored %d times", err, stored)
	}
}
