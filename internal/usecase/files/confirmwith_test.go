package files

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

var errChange = errors.New("the change was refused")

// keep stores a change that uses the files, in repo.
func keep(repo *memRepo) func(RecordFiles) error {
	return func(record RecordFiles) error { return record(context.Background(), repo) }
}

// A refused change leaves neither a record nor used-up uploads, so the next
// try goes through without another upload.
func TestConfirmWithARefusedChangeKeepsNothing(t *testing.T) {
	s, repo, blobs := newSvc()
	refs := []media.FileRef{ref(shaA, 10), ref(shaB, 20), ref(shaA, 10)}
	uploadAs(t, s, blobs, "o_1", refs[0])
	uploadAs(t, s, blobs, "o_1", refs[1])
	if err := s.ConfirmWith(t.Context(), "o_1", refs, func(record RecordFiles) error { return errChange }); !errors.Is(err, errChange) {
		t.Fatal(err)
	}
	if len(repo.recs) != 0 {
		t.Fatalf("records of a refused change: %+v", repo.recs)
	}
	if err := s.ConfirmWith(t.Context(), "o_1", refs, keep(repo)); err != nil || len(repo.recs) != 2 {
		t.Fatalf("the next try: %v, %d records", err, len(repo.recs))
	}
	if g, _ := repo.UploadGrants(t.Context(), "o_1", shaA, time.Time{}); len(g) != 0 {
		t.Errorf("the upload can be used again: %+v", g)
	}
	if err := s.ConfirmWith(t.Context(), "o_1", refs, keep(repo)); err != nil {
		t.Errorf("files on record: %v", err)
	}
}

// The error says which file it is, and the change isn't tried.
func TestConfirmWithNamesTheRefusedFile(t *testing.T) {
	s, repo, blobs := newSvc()
	s.UseQuota(&quotaRepo{repo: repo, max: 25})
	const shaC = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	uploadAs(t, s, blobs, "o_1", ref(shaA, 10))
	uploadAs(t, s, blobs, "o_1", ref(shaB, 20))
	for name, c := range map[string]struct {
		second media.FileRef
		kind   kernel.Kind
	}{
		"not uploaded":            {ref(shaC, 10), kernel.KindInvalid},
		"a bad hash":              {ref("nope", 10), kernel.KindInvalid},
		"the same, another size":  {ref(shaA, 11), kernel.KindInvalid},
		"too much with the first": {ref(shaB, 20), kernel.KindForbidden},
	} {
		err := s.ConfirmWith(t.Context(), "o_1", []media.FileRef{ref(shaA, 10), c.second}, func(RecordFiles) error {
			t.Errorf("%s: the change was tried", name)
			return nil
		})
		var refused *RefusedFile
		if !errors.As(err, &refused) || refused.At != 1 || !kernel.Is(err, c.kind) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(repo.recs) != 0 {
		t.Errorf("records: %+v", repo.recs)
	}
}

// Another upload can't take the room a change was given until it is stored.
func TestConfirmWithHoldsTheRoom(t *testing.T) {
	s, repo, blobs := newSvc()
	s.UseQuota(&quotaRepo{repo: repo, max: 25})
	uploadAs(t, s, blobs, "o_1", ref(shaA, 20))
	uploadAs(t, s, blobs, "o_1", ref(shaB, 20))
	other := make(chan error, 1)
	err := s.ConfirmWith(t.Context(), "o_1", []media.FileRef{ref(shaA, 20)}, func(record RecordFiles) error {
		go func() { other <- s.Confirm(context.Background(), "o_1", []media.FileRef{ref(shaB, 20)}) }()
		return record(context.Background(), repo)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-other; !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("both fit: %v", err)
	}
}

// On a store that can't check uploads the proof is at a spare key: it stays
// while the change may be tried again, and goes once it is stored.
func TestConfirmWithKeepsTheProofForTheNextTry(t *testing.T) {
	s, repo, blobs := newSvc()
	blobs.anyHash = true
	want := []byte("the report")
	r := media.FileRef{SHA256: hashOf(want), Size: int64(len(want)), Type: media.TypePDF, Name: "r.pdf"}
	for _, owner := range []kernel.OwnerID{"o_1", "o_2"} {
		if _, err := s.PrepareUpload(t.Context(), owner, []media.FileRef{r}); err != nil {
			t.Fatal(err)
		}
		blobs.putBytes(r.SHA256, want)
		if owner == "o_1" {
			if err := s.Confirm(t.Context(), owner, []media.FileRef{r}); err != nil {
				t.Fatal(err)
			}
		}
	}
	refuse := func(RecordFiles) error { return errChange }
	if err := s.ConfirmWith(t.Context(), "o_2", []media.FileRef{r}, refuse); !errors.Is(err, errChange) {
		t.Fatal(err)
	}
	if err := s.ConfirmWith(t.Context(), "o_2", []media.FileRef{r}, keep(repo)); err != nil {
		t.Fatalf("the next try: %v", err)
	}
	if len(blobs.staged) != 0 {
		t.Error("the spare key was left behind")
	}
}
