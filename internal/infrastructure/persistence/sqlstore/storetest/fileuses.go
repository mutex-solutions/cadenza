package storetest

// The life of a stored file, through the real library and file services: it
// stays while anything uses it, whatever happens at the same moment, and its
// record and bytes go once nothing does.

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func fileUseTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"FilesOfDiscardedDraft":     testFilesOfDiscardedDraft,
		"FilesNeverConfirmed":       testFilesNeverConfirmed,
		"FilesInUseStay":            testFilesInUseStay,
		"FilesOfTwoArtifacts":       testFilesOfTwoArtifacts,
		"FilesOfTwoOwners":          testFilesOfTwoOwners,
		"FilesForgottenAfterCheck":  testFilesForgottenAfterCheck,
		"FilesUsedDuringSweep":      testFilesUsedDuringSweep,
		"FilesOfPublishedOrDropped": testFilesOfPublishedOrDropped,
		"FilesOfDeletedAccount":     testFilesOfDeletedAccount,
		"FilesStorageFailsHalfway":  testFilesStorageFailsHalfway,
		"UnpostedFiles":             testUnpostedFiles,
		"PendingFiles":              testPendingFiles,
	}
}

// A discarded draft's files stay for a day, so a tab that still has it open
// can save it again, then go.
func testFilesOfDiscardedDraft(t *testing.T, s Store) {
	w := newFileWorld(s)
	pic := w.stored(t, "pic")
	id := w.draft(t, pic)
	must(t, w.lib.DiscardDraft(ctx, owner, id))
	w.clock.Advance(20 * time.Hour)
	w.sweeps(t)
	w.wantKept(t, owner, pic)
	must(t, w.lib.DiscardDraft(ctx, owner, w.draft(t, pic)))
	w.clock.Advance(20 * time.Hour)
	w.sweeps(t)
	w.wantKept(t, owner, pic)
	w.clock.Advance(3 * time.Hour)
	w.sweeps(t)
	w.wantGone(t, owner, pic)
	w.wantPending(t, 0)
}

// Bytes of an upload nobody confirmed go once it can't be confirmed any
// more, and not before.
func testFilesNeverConfirmed(t *testing.T, s Store) {
	w := newFileWorld(s)
	late := w.upload(t, owner, "late")
	never := w.upload(t, owner, "never")
	w.clock.Advance(files.UploadGrantTTL - time.Minute)
	must(t, s.Files().AddPendingFile(ctx, late.SHA256))
	_, err := w.lib.Sweep(ctx)
	must(t, err)
	w.artifact(t, late)
	w.clock.Advance(time.Hour)
	w.sweeps(t)
	w.wantKept(t, owner, late)
	w.wantGone(t, owner, never)
	if ups, err := s.Files().ExpiredUploads(ctx, w.clock.Now(), 10); err != nil || len(ups) != 0 {
		t.Fatalf("uploads left: %+v %v", ups, err)
	}
	w.wantPending(t, 0)
}

// A version, a reply, a draft, a copy held here and a preview each keep
// their file, however old.
func testFilesInUseStay(t *testing.T, s Store) {
	w := newFileWorld(s)
	version, reply, inDraft, copied, preview, unused := w.stored(t, "version"), w.stored(t, "reply"),
		w.stored(t, "draft"), w.stored(t, "copy"), w.stored(t, "preview"), w.stored(t, "unused")
	version.PreviewSHA256 = preview.SHA256
	// The apps upload a photo reply's preview and only name it in the reply.
	small := w.upload(t, owner, "small")
	reply.PreviewSHA256 = small.SHA256
	id := w.artifact(t, version)
	posts, err := s.Library().ListPosts(ctx, owner, id)
	must(t, err)
	_, err = w.lib.AddReply(ctx, owner, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: "see", Files: []media.FileRef{reply}})
	must(t, err)
	w.draft(t, inDraft)
	content := sharing.CopyContent{Title: "Copy", Kind: "post", Version: 1, Post: library.PostView{Attachments: []library.AttachmentView{{File: &copied}}}}
	c, err := sharing.NewCopy(owner, sharingdomain.AudiencePublic, content, sharing.CopyOrigin{}, t0)
	must(t, err)
	must(t, s.Sharing().InTx(ctx, func(r sharing.Repo) error {
		return firstErr(r.HoldFiles(ctx, owner, []string{copied.SHA256}), r.CreateCopy(ctx, c))
	}))
	w.clock.Advance(60 * 24 * time.Hour)
	w.sweeps(t)
	for _, ref := range []media.FileRef{version, reply, inDraft, copied, preview, small} {
		w.wantKept(t, owner, ref)
	}
	w.wantGone(t, owner, unused)
}

// One file in two artifacts stays until the second is purged.
func testFilesOfTwoArtifacts(t *testing.T, s Store) {
	w := newFileWorld(s)
	pic := w.stored(t, "pic")
	first, second := w.artifact(t, pic), w.artifact(t, pic)
	must(t, w.lib.Delete(ctx, owner, first))
	w.clock.Advance(library.DeleteGrace + 48*time.Hour)
	w.sweeps(t)
	w.wantKept(t, owner, pic)
	must(t, w.lib.Delete(ctx, owner, second))
	w.clock.Advance(library.DeleteGrace)
	w.sweeps(t)
	w.wantGone(t, owner, pic)
}

// Bytes two owners have, or one has and another is uploading, outlive one
// letting go.
func testFilesOfTwoOwners(t *testing.T, s Store) {
	const other = kernel.OwnerID("o_other")
	w := newFileWorld(s)
	shared, coming := w.stored(t, "shared"), w.stored(t, "coming")
	w.upload(t, other, "shared")
	must(t, w.files.Confirm(ctx, other, []media.FileRef{shared}))
	w.clock.Advance(48 * time.Hour)
	w.upload(t, other, "coming")
	must(t, w.forget(owner, shared.SHA256))
	must(t, w.forget(owner, coming.SHA256))
	w.wantKept(t, other, shared)
	if !w.hasBytes(coming) || w.recorded(t, owner, coming) {
		t.Fatal("the upload in progress lost its bytes, or the first owner kept the file")
	}
	must(t, w.files.Confirm(ctx, other, []media.FileRef{coming}))
	w.wantKept(t, other, coming)
	must(t, w.forget(other, coming.SHA256))
	w.wantGone(t, other, coming)
}

// A sweep that forgets a file right after a save checked it: the save is
// refused, never stored without its file.
func testFilesForgottenAfterCheck(t *testing.T, s Store) {
	w := newFileWorld(s)
	id := w.artifact(t, w.stored(t, "first"))
	posts, err := s.Library().ListPosts(ctx, owner, id)
	must(t, err)
	refs := func(f media.FileRef) []media.FileRef { return []media.FileRef{f} }
	for name, use := range map[string]func(f media.FileRef) error{
		"upload": func(f media.FileRef) error {
			_, err := w.lib.Upload(ctx, owner, library.UploadArtifactInput{Files: refs(f)})
			return err
		},
		"draft": func(f media.FileRef) error {
			_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "x", Files: refs(f)})
			return err
		},
		"reply": func(f media.FileRef) error {
			_, err := w.lib.AddReply(ctx, owner, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: "see", Files: refs(f)})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			pic := w.stored(t, name)
			w.files.confirmed = func() { must(t, w.forget(owner, pic.SHA256)) }
			err := use(pic)
			w.files.confirmed = nil
			if !kernel.Is(err, kernel.KindConflict) {
				t.Fatalf("stored without its file: %v", err)
			}
			w.upload(t, owner, name)
			must(t, use(pic))
			w.wantKept(t, owner, pic)
		})
	}
	err = s.Sharing().InTx(ctx, func(r sharing.Repo) error { return r.HoldFiles(ctx, owner, []string{sha('9')}) })
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a copy holding a file that is gone: %v", err)
	}
}

// Files start to be used while a sweep forgets them. On Postgres the two
// really run side by side: whatever was saved has its file.
func testFilesUsedDuringSweep(t *testing.T, s Store) {
	w := newFileWorld(s)
	refs := make([]media.FileRef, racePairs)
	for i := range refs {
		refs[i] = w.stored(t, fmt.Sprintf("raced %d", i))
	}
	w.clock.Advance(48 * time.Hour)
	used, forgot := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) {
		if p%4 < 2 {
			_, used[p] = w.lib.Upload(ctx, owner, library.UploadArtifactInput{Files: refs[p : p+1]})
		} else {
			_, used[p] = w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "x", Files: refs[p : p+1]})
		}
	}, func(p int) { forgot[p] = w.forget(owner, refs[p].SHA256) })
	for p, ref := range refs {
		must(t, forgot[p])
		switch {
		case used[p] == nil:
			w.wantKept(t, owner, ref)
		case kernel.Is(used[p], kernel.KindConflict), kernel.Is(used[p], kernel.KindInvalid):
			w.wantGone(t, owner, ref)
		default:
			t.Fatalf("pair %d: %v", p, used[p])
		}
	}
}

// A draft is published while another tab discards it: exactly one happens,
// and a published version keeps its files.
func testFilesOfPublishedOrDropped(t *testing.T, s Store) {
	w := newFileWorld(s)
	refs, ids := make([]media.FileRef, racePairs), make([]string, racePairs)
	for i := range refs {
		refs[i] = w.stored(t, fmt.Sprintf("raced %d", i))
		ids[i] = w.draft(t, refs[i])
	}
	published, discarded := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { _, published[p] = w.lib.PublishDraft(ctx, owner, ids[p]) },
		func(p int) { discarded[p] = w.lib.DiscardDraft(ctx, owner, ids[p]) })
	w.clock.Advance(48 * time.Hour)
	w.sweeps(t)
	for p, ref := range refs {
		if published[p] == nil {
			wantNotFound(t, discarded[p])
			w.wantKept(t, owner, ref)
			continue
		}
		wantNotFound(t, published[p])
		must(t, discarded[p])
		w.wantGone(t, owner, ref)
	}
}

// Deleting an account notes its files for the sweep in the same transaction,
// so bytes go even if storage was down then, uploads in progress included.
func testFilesOfDeletedAccount(t *testing.T, s Store) {
	const other = kernel.OwnerID("o_other")
	w := newFileWorld(s)
	a := &account.Account{ID: owner, Email: "mai@example.com", Role: account.RoleMember, CreatedAt: t0}
	must(t, s.Account().CreateAccount(ctx, a))
	own, shared := w.stored(t, "own"), w.stored(t, "shared")
	w.upload(t, other, "shared")
	must(t, w.files.Confirm(ctx, other, []media.FileRef{shared}))
	must(t, w.s.Library().CreateDraft(ctx, &library.Draft{ID: "d_other", Owner: other, Title: "x", Files: []media.FileRef{shared},
		CreatedAt: t0, UpdatedAt: t0}))
	w.artifact(t, own, shared)
	coming := w.upload(t, owner, "coming")
	gone, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: owner, Email: a.Email, Role: a.Role, Actor: owner,
		Log: account.Action{ID: "al_1", At: t0, Actor: owner, Action: "delete-self", Target: string(owner)}})
	must(t, err)
	if len(gone) != 2 {
		t.Fatalf("files of the account: %v", gone)
	}
	w.wantPending(t, 2)
	w.clock.Advance(files.UploadGrantTTL + time.Minute)
	w.sweeps(t)
	w.wantGone(t, owner, own)
	w.wantGone(t, owner, coming)
	w.wantKept(t, other, shared)
	w.wantPending(t, 0)
}

// Storage that stops answering halfway leaves the rest noted, and the next
// sweep finishes.
func testFilesStorageFailsHalfway(t *testing.T, s Store) {
	w := newFileWorld(s)
	refs := []media.FileRef{w.upload(t, owner, "a"), w.upload(t, owner, "b"), w.stored(t, "c"), w.stored(t, "d")}
	w.clock.Advance(48 * time.Hour)
	w.blobs.allow = 1
	if _, err := w.lib.Sweep(ctx); err == nil {
		t.Fatal("a failed delete must be reported")
	}
	w.wantPending(t, 3) // one upload, and the two files just let go
	if _, err := w.lib.Sweep(ctx); err == nil {
		t.Fatal("a failed delete must be reported")
	}
	w.wantPending(t, 3)
	w.blobs.allow = -1
	w.sweeps(t)
	for _, ref := range refs {
		w.wantGone(t, owner, ref)
	}
	w.wantPending(t, 0)
}

// The sweep's candidates: old enough, in no artifact, in the hash range.
func testUnpostedFiles(t *testing.T, s Store) {
	w := newFileWorld(s)
	r := s.Library()
	for _, c := range []byte("159c") {
		must(t, s.Files().SaveFile(ctx, fileRecord(sha(c), 1)))
	}
	w.artifact(t, media.FileRef{SHA256: sha('5'), Size: 1, Type: media.TypePNG, Name: "shot.png"})
	list := func(from, below string, limit int) string {
		t.Helper()
		got, err := r.UnpostedFiles(ctx, t0.Add(time.Hour), from, below, limit)
		must(t, err)
		out := ""
		for _, f := range got {
			if f.Owner != owner {
				t.Fatalf("owner: %+v", f)
			}
			out += f.SHA256[:1]
		}
		return out
	}
	if a, b, c := list("", "g", 10), list("2", "g", 1), list("", "a", 10); a != "19c" || b != "9" || c != "19" {
		t.Fatalf("listed %q, %q, %q", a, b, c)
	}
	if got, err := r.UnpostedFiles(ctx, t0, "", "g", 10); err != nil || len(got) != 0 {
		t.Fatalf("stored just now: %+v %v", got, err)
	}
	for c, want := range map[byte]bool{'5': true, '1': false} {
		if used, err := r.FileUsed(ctx, library.OwnedFile{Owner: owner, SHA256: sha(c)}); err != nil || used != want {
			t.Fatalf("file %c used: %v %v", c, used, err)
		}
	}
}

func testPendingFiles(t *testing.T, s Store) {
	f := s.Files()
	for _, c := range []byte("3211") {
		must(t, f.AddPendingFile(ctx, sha(c)))
	}
	must(t, f.ClearPendingFile(ctx, sha('2')))
	page, err := s.Library().PendingFiles(ctx, "", 1)
	must(t, err)
	rest, err := s.Library().PendingFiles(ctx, sha('1'), 10)
	must(t, err)
	if len(page) != 1 || page[0] != sha('1') || len(rest) != 1 || rest[0] != sha('3') {
		t.Fatalf("pages: %v %v", page, rest)
	}
}
