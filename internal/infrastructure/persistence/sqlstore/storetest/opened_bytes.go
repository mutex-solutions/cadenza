package storetest

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The text of an artifact opened from a file counts as stored, byte for byte;
// that of any other, and what belongs to another account, doesn't.
func testOpenedTextTakesRoom(t *testing.T, s Store) {
	t.Helper()
	lib := s.Library()
	usage := func() int64 {
		t.Helper()
		u, err := s.Account().Usage(ctx, owner)
		must(t, err)
		all, err := s.Account().AllUsage(ctx)
		must(t, err)
		if all[owner].Artifacts != u.Artifacts {
			t.Errorf("the account has %d artifacts including drafts, admins see %d", u.Artifacts, all[owner].Artifacts)
		}
		if all[owner].Bytes != u.Bytes {
			t.Errorf("the account stores %d bytes, admins see %d", u.Bytes, all[owner].Bytes)
		}
		return u.Bytes
	}
	before := usage()
	var ids []string
	for _, title := range []string{"opened", "made"} {
		th, err := library.NewOwnerArtifact(owner, librarydomain.KindUpload, title, t0)
		must(t, err)
		ids = append(ids, th.ID)
		must(t, lib.CreateThread(ctx, th))
		must(t, lib.CreatePost(ctx, &library.Post{ID: "p_" + title, Owner: owner, ThreadID: th.ID, Seq: 1, RetryID: title, Summary: "cà", SummaryHTML: "<p>cà</p>", CreatedAt: t0,
			Attachments: []library.Attachment{{Template: "note", Version: 1, Data: json.RawMessage(`{"a":1}`), View: json.RawMessage(`{"b":22}`)},
				{Index: 1, Template: "note", Version: 1, Data: json.RawMessage(`{}`), View: json.RawMessage(`{}`)}}}))
	}
	must(t, s.Settings().SetSetting(ctx, "file_origin:o_2:"+ids[1], "{}"))
	if got := usage(); got != before {
		t.Errorf("what the account made takes %d bytes", got-before)
	}
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(owner)+":"+ids[0], "{}"))
	if got := usage() - before; got != 3+10+7+8+2+2 {
		t.Errorf("the opened artifact takes %d bytes, want 32", got)
	}
	testDeletedTextTakesRoom(t, s, usage)
}

// A deleted artifact's text stays stored until the purge, and counts until then.
func testDeletedTextTakesRoom(t *testing.T, s Store, usage func() int64) {
	t.Helper()
	lib := s.Library()
	before := usage()
	th, err := library.NewOwnerArtifact(owner, librarydomain.KindUpload, "deleted", t0)
	must(t, err)
	must(t, lib.CreateThread(ctx, th))
	must(t, lib.CreatePost(ctx, &library.Post{ID: "p_deleted", Owner: owner, ThreadID: th.ID, Seq: 1, RetryID: "deleted", Summary: "cà", SummaryHTML: "<p>cà</p>", CreatedAt: t0}))
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(owner)+":"+th.ID, "{}"))
	must(t, lib.RemoveArtifact(ctx, th, t0))
	if got := usage() - before; got != 3+10 {
		t.Errorf("deleted, the opened artifact takes %d bytes, want 13", got)
	}
	_, err = lib.PurgeArtifact(ctx, owner, th.ID, library.ContentFiles{})
	must(t, err)
	if got := usage(); got != before {
		t.Errorf("purged, the opened artifact takes %d bytes", got-before)
	}
}
