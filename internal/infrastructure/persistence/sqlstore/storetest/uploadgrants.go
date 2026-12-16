package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// An upload grant is per owner, the newest replaces the last (with its
// upload id), it is not found once older than since, granting drops the
// owner's expired ones, and consuming deletes only the matching upload id.
func testUploadGrants(t *testing.T, s Store) {
	f := s.Files()
	sha := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	_, err := f.UploadGrant(ctx, owner, sha, t0)
	wantNotFound(t, err)
	must(t, f.GrantUpload(ctx, owner, sha, files.Grant{Size: 10, UploadID: "u_1"}, t0, t0.Add(-time.Hour)))
	must(t, f.GrantUpload(ctx, owner, sha, files.Grant{Size: 12, UploadID: "u_2"}, t0.Add(time.Minute), t0.Add(-time.Hour)))
	if g, err := f.UploadGrant(ctx, owner, sha, t0); err != nil || g.Size != 12 || g.UploadID != "u_2" {
		t.Fatalf("grant = %+v %v, want the newest", g, err)
	}
	_, err = f.UploadGrant(ctx, "o_other", sha, t0)
	wantNotFound(t, err)
	_, err = f.UploadGrant(ctx, owner, sha, t0.Add(2*time.Minute))
	wantNotFound(t, err)
	must(t, f.ConsumeUploadGrant(ctx, owner, sha, "u_1"))
	if g, err := f.UploadGrant(ctx, owner, sha, t0); err != nil || g.UploadID != "u_2" {
		t.Fatalf("consuming another id dropped the grant: %+v %v", g, err)
	}
	must(t, f.ConsumeUploadGrant(ctx, owner, sha, "u_2"))
	_, err = f.UploadGrant(ctx, owner, sha, time.Time{})
	wantNotFound(t, err)
	other := "1111111111111111111111111111111111111111111111111111111111111111"
	must(t, f.GrantUpload(ctx, owner, other, files.Grant{Size: 1, UploadID: "u_3"}, t0.Add(time.Hour), t0.Add(30*time.Minute)))
	_, err = f.UploadGrant(ctx, owner, sha, time.Time{})
	wantNotFound(t, err)
}
