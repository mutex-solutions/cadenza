package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testRetention: the setting round-trips, only owners who delete archived
// artifacts are listed, and a deleted artifact is due after its time and
// gone from the due list once purged.
func testRetention(t *testing.T, s Store) {
	r := s.Library()
	if days, err := r.GetRetention(ctx, owner); err != nil || days != 0 {
		t.Fatalf("unset is 0: %d %v", days, err)
	}
	must(t, r.SetRetention(ctx, owner, 30, t0))
	must(t, r.SetRetention(ctx, owner, 90, t0))
	if days, err := r.GetRetention(ctx, owner); err != nil || days != 90 {
		t.Fatalf("set twice keeps the last: %d %v", days, err)
	}
	ps, err := r.RetentionPolicies(ctx)
	must(t, err)
	if len(ps) != 1 || ps[0].Owner != owner || ps[0].ArchivedDays != 90 {
		t.Fatalf("policies: %+v", ps)
	}

	c := ownerCanvas(t, s, "Old plan")
	must(t, r.RemoveArtifact(ctx, c, t0.Add(time.Hour)))
	due, err := r.DueDeletions(ctx, t0, 10)
	must(t, err)
	if len(due) != 0 {
		t.Fatalf("not due before its time: %+v", due)
	}
	due, err = r.DueDeletions(ctx, t0.Add(2*time.Hour), 10)
	must(t, err)
	if len(due) != 1 || due[0].ArtifactID != c.ID || due[0].Owner != owner {
		t.Fatalf("due: %+v", due)
	}
	_, err = r.PurgeArtifact(ctx, owner, c.ID, library.ContentFiles{})
	must(t, err)
	due, err = r.DueDeletions(ctx, t0.Add(2*time.Hour), 10)
	must(t, err)
	if len(due) != 0 {
		t.Fatalf("purged artifacts are no longer due: %+v", due)
	}
}
