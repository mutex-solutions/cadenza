package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// An upload grant is per owner, the newest replaces the last (with its
// upload id), it is not found once older than since, consuming deletes only
// the matching upload id, and an expired one is kept until then: it is the
// only record of the bytes it put.
func testUploadGrants(t *testing.T, s Store) {
	f := s.Files()
	sha := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	_, err := f.UploadGrant(ctx, owner, sha, t0)
	wantNotFound(t, err)
	must(t, f.GrantUpload(ctx, owner, sha, files.Grant{Size: 10, UploadID: "u_1"}, t0))
	must(t, f.GrantUpload(ctx, owner, sha, files.Grant{Size: 12, UploadID: "u_2"}, t0.Add(time.Minute)))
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
	expiredGrants(t, f)
}

func expiredGrants(t *testing.T, f files.Repo) {
	t.Helper()
	must(t, f.GrantUpload(ctx, owner, sha('1'), files.Grant{Size: 1, UploadID: "u_old"}, t0))
	must(t, f.GrantUpload(ctx, "o_other", sha('1'), files.Grant{Size: 1, UploadID: "u_new"}, t0.Add(time.Hour)))
	ups, err := f.ExpiredUploads(ctx, t0.Add(time.Hour), 10)
	must(t, err)
	if len(ups) != 1 || ups[0] != (files.ExpiredUpload{Owner: owner, SHA256: sha('1'), UploadID: "u_old"}) {
		t.Fatalf("expired: %+v", ups)
	}
	for since, want := range map[time.Time]bool{t0.Add(time.Hour): true, t0.Add(2 * time.Hour): false} {
		if got, err := f.UploadExpected(ctx, sha('1'), since); err != nil || got != want {
			t.Fatalf("expected since %v: %v %v", since, got, err)
		}
	}
}
