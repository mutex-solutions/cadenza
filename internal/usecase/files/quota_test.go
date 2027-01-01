package files

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

type quotaRepo struct {
	repo *memRepo
	max  int64
	// changes counts OneChange, checks the checks outside of one.
	changes, checks int
}

type inChange struct{}

func (q *quotaRepo) AllowBytes(ctx context.Context, owner kernel.OwnerID, add int64) error {
	q.repo.mu.Lock()
	defer q.repo.mu.Unlock()
	if ctx.Value(inChange{}) == nil {
		q.checks++
	}
	var n int64
	for _, r := range q.repo.recs {
		if r.Owner == owner {
			n += r.Size
		}
	}
	if n+add > q.max {
		return kernel.Forbidden("this account has reached its storage limit")
	}
	return nil
}

func (q *quotaRepo) OneChange(ctx context.Context) context.Context {
	q.changes++
	return context.WithValue(ctx, inChange{}, true)
}

// AllowAfter and AllowKept count every record, as AllowBytes does.
func (q *quotaRepo) AllowAfter(ctx context.Context, owner kernel.OwnerID, _, add int64) error {
	return q.AllowBytes(ctx, owner, add)
}

func (q *quotaRepo) AllowKept(ctx context.Context, owner kernel.OwnerID, add int64) error {
	return q.AllowBytes(ctx, owner, add)
}

func (q *quotaRepo) StorageLimit(kernel.OwnerID) int64 { return q.max }

// Preparing several uploads that each fit the quota must not let all of
// them confirm: bytes are charged when a file is first recorded.
func TestQuotaIsCheckedAgainWhenConfirming(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	q := &quotaRepo{repo: repo, max: 1 << 20}
	s.UseQuota(q)
	refs := make([]media.FileRef, 5)
	for i := range refs {
		refs[i] = ref(strings.Repeat("abcdef"[i:i+1], 64), 1<<20)
		if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{refs[i]}); err != nil {
			t.Fatalf("prepare %d: %v", i, err)
		}
		blobs.put(refs[i].SHA256, refs[i].Size)
	}
	if err := s.Confirm(ctx, "o_1", []media.FileRef{refs[0]}); err != nil {
		t.Fatal(err)
	}
	for i, r := range refs[1:] {
		if err := s.Confirm(ctx, "o_1", []media.FileRef{r}); !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("confirm %d over quota: %v", i+1, err)
		}
	}
	if _, err := repo.GetFile(ctx, "o_1", refs[1].SHA256); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("an over-quota file was recorded: %v", err)
	}
	if err := s.Confirm(ctx, "o_1", []media.FileRef{refs[0]}); err != nil {
		t.Fatalf("re-confirming a recorded file must not charge it again: %v", err)
	}
}

// A multi-file confirm that fails over quota halfway says which earlier
// files were kept, and keeps only those.
func TestConfirmOverQuotaNamesAlreadyStoredFiles(t *testing.T) {
	s, repo, blobs := newSvc()
	ctx := context.Background()
	s.UseQuota(&quotaRepo{repo: repo, max: 1 << 20})
	first := ref(shaA, 600<<10)
	first.Name = "first.bin"
	second := ref(shaB, 600<<10)
	second.Name = "second.bin"
	for _, r := range []media.FileRef{first, second} {
		if _, err := s.PrepareUpload(ctx, "o_1", []media.FileRef{r}); err != nil {
			t.Fatal(err)
		}
		blobs.put(r.SHA256, r.Size)
	}
	err := s.Confirm(ctx, "o_1", []media.FileRef{first, second})
	if !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("confirm over quota: %v", err)
	}
	var ke *kernel.Error
	if !errors.As(err, &ke) || !strings.Contains(ke.Fix, `"first.bin"`) || strings.Contains(ke.Fix, `"second.bin"`) {
		t.Fatalf("the error must name the kept file: %+v", err)
	}
	if _, err := repo.GetFile(ctx, "o_1", shaA); err != nil {
		t.Fatalf("the first file must be kept: %v", err)
	}
	if _, err := repo.GetFile(ctx, "o_1", shaB); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the second file must not be kept: %v", err)
	}
}

// However many files a change brings, what the account uses is read for it once.
func TestTheFilesOfAChangeAreCheckedAsOne(t *testing.T) {
	store := func(RecordFiles) error { return nil }
	for name, confirm := range map[string]func(*Service, []media.FileRef) error{
		"Confirm":     func(s *Service, refs []media.FileRef) error { return s.Confirm(t.Context(), "o_1", refs) },
		"ConfirmWith": func(s *Service, refs []media.FileRef) error { return s.ConfirmWith(t.Context(), "o_1", refs, store) },
		"ConfirmFor": func(s *Service, refs []media.FileRef) error {
			return s.ConfirmFor(t.Context(), "o_1", "o_2", refs, store)
		},
	} {
		s, repo, blobs := newSvc()
		refs := []media.FileRef{ref(shaA, 10), ref(shaB, 20)}
		if _, err := s.PrepareUpload(t.Context(), "o_1", refs); err != nil {
			t.Fatal(err)
		}
		for _, r := range refs {
			blobs.put(r.SHA256, r.Size)
		}
		q := &quotaRepo{repo: repo, max: 1000}
		s.UseQuota(q)
		if err := confirm(s, refs); err != nil || q.changes == 0 || q.checks != 0 {
			t.Errorf("%s: %v, %d changes, %d checks outside of one", name, err, q.changes, q.checks)
		}
	}
}
