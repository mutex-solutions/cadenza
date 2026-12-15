package storetest

import (
	"testing"
	"time"
)

// An upload grant is per owner, the newest replaces the last, it is not
// found once older than since, and granting drops the owner's expired ones.
func testUploadGrants(t *testing.T, s Store) {
	f := s.Files()
	sha := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	_, err := f.UploadGrant(ctx, owner, sha, t0)
	wantNotFound(t, err)
	must(t, f.GrantUpload(ctx, owner, sha, 10, t0, t0.Add(-time.Hour)))
	must(t, f.GrantUpload(ctx, owner, sha, 12, t0.Add(time.Minute), t0.Add(-time.Hour)))
	if size, err := f.UploadGrant(ctx, owner, sha, t0); err != nil || size != 12 {
		t.Fatalf("grant = %d %v, want the newest", size, err)
	}
	_, err = f.UploadGrant(ctx, "o_other", sha, t0)
	wantNotFound(t, err)
	_, err = f.UploadGrant(ctx, owner, sha, t0.Add(2*time.Minute))
	wantNotFound(t, err)
	other := "1111111111111111111111111111111111111111111111111111111111111111"
	must(t, f.GrantUpload(ctx, owner, other, 1, t0.Add(time.Hour), t0.Add(30*time.Minute)))
	_, err = f.UploadGrant(ctx, owner, sha, time.Time{})
	wantNotFound(t, err)
}
