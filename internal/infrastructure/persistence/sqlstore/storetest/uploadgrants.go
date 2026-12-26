package storetest

import (
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Upload grants are per owner and stand beside each other, newest first, each
// with its session; one is not found once older than since, granting drops the
// owner's expired ones, and consuming deletes only the matching upload id.
func testUploadGrants(t *testing.T, s Store) {
	f := s.Files()
	sha := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	want := func(why string, since time.Time, grants ...files.Grant) {
		t.Helper()
		if got, err := f.UploadGrants(ctx, owner, sha, since); err != nil || !slices.Equal(got, grants) {
			t.Fatalf("%s: grants %+v %v, want %+v", why, got, err, grants)
		}
	}
	want("none handed out", t0)
	first, second := files.Grant{Size: 10, UploadID: "u_1", SessionID: "s_1"}, files.Grant{Size: 12, UploadID: "u_2"}
	must(t, f.GrantUpload(ctx, owner, sha, first, t0, t0.Add(-time.Hour)))
	must(t, f.GrantUpload(ctx, owner, sha, second, t0.Add(time.Minute), t0.Add(-time.Hour)))
	want("two uploads of one file", t0, second, first)
	want("the first is too old", t0.Add(time.Second), second)
	want("both are too old", t0.Add(2*time.Minute))
	if got, err := f.UploadGrants(ctx, "o_other", sha, t0); err != nil || len(got) != 0 {
		t.Fatalf("another owner's grants: %+v %v", got, err)
	}
	unfinished := func(why string, since time.Time, bytes int64) {
		t.Helper()
		if got, err := f.UnfinishedBytes(ctx, owner, since); err != nil || got != bytes {
			t.Fatalf("%s: %d unfinished bytes %v, want %d", why, got, err, bytes)
		}
	}
	granted := func(why string, since time.Time, bytes int64) {
		t.Helper()
		if got, err := f.GrantedBytes(ctx, owner, since); err != nil || got != bytes {
			t.Fatalf("%s: %d granted bytes %v, want %d", why, got, err, bytes)
		}
	}
	stored := "2222222222222222222222222222222222222222222222222222222222222222"
	must(t, f.GrantUpload(ctx, owner, stored, files.Grant{Size: 7, UploadID: "u_4"}, t0, t0.Add(-time.Hour)))
	unfinished("one file twice, and another", t0, 19)
	unfinished("all are too old", t0.Add(2*time.Minute), 0)
	must(t, f.SaveFile(ctx, &files.Record{Owner: owner, SHA256: stored, Size: 7, Type: "text/plain", Name: "a", CreatedAt: t0}))
	unfinished("a stored file is finished", t0, 12)
	granted("every upload, also of the stored file", t0, 29)
	granted("only the later one", t0.Add(time.Second), 12)
	must(t, f.ConsumeUploadGrant(ctx, owner, sha, "u_2"))
	want("one consumed", time.Time{}, first)
	other := "1111111111111111111111111111111111111111111111111111111111111111"
	must(t, f.GrantUpload(ctx, owner, other, files.Grant{Size: 1, UploadID: "u_3"}, t0.Add(time.Hour), t0.Add(30*time.Minute)))
	want("dropped as expired", time.Time{})
}
