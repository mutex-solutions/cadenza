package storetest

// What the hourly sweep must leave alone. A file with no use on record is not
// proof that nothing needs it, so the sweep deletes only the files of an
// artifact it purges.

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func fileKeepingTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"SentToOthers":    testSentToOthers,
		"SweepKeepsFiles": testSweepKeepsFiles,
		"UploadedAgain":   testUploadedAgain,
		"ReplyPreviews":   testReplyPreviews,
	}
}

// keptFile is a file the sweep has to leave as it is: its bytes, its record
// if it has one, and its upload grant if it has one.
type keptFile struct {
	why              string
	ref              media.FileRef
	recorded, upload bool
}

func testSweepKeepsFiles(t *testing.T, s Store) {
	w := newFileWorld(s)
	purged := w.stored(t, "purged")
	doomed, _ := w.artifact(t, purged)
	must(t, w.lib.Delete(ctx, owner, doomed))
	w.clock.Advance(time.Hour)
	kept := looksUnused(t, w)

	w.clock.Advance(library.DeleteGrace - 2*time.Hour)
	w.sweepsKeep(t, kept, library.SweepResult{})
	if !w.recorded(t, purged) || len(w.blobs.deleted) != 0 {
		t.Fatalf("deleted before anything was due: %v", w.blobs.deleted)
	}

	// The purge still takes the deleted artifact's file, and only that one.
	w.clock.Advance(time.Hour)
	w.sweepsKeep(t, kept, library.SweepResult{Purged: 1})
	w.clock.Advance(60 * 24 * time.Hour)
	w.sweepsKeep(t, kept, library.SweepResult{})
	if w.recorded(t, purged) || !slices.Equal(w.blobs.deleted, []string{purged.SHA256}) {
		t.Fatalf("storage deletes %v, want only the purged artifact's file", w.blobs.deleted)
	}
}

// sweepsKeep sweeps once, wants it to do what res says, and checks kept.
func (w *fileWorld) sweepsKeep(t *testing.T, kept []keptFile, want library.SweepResult) {
	t.Helper()
	res, err := w.lib.Sweep(ctx)
	must(t, err)
	if res != want {
		t.Fatalf("sweep did %+v, want %+v", res, want)
	}
	for _, k := range kept {
		_, bytes := w.blobs.objs[k.ref.SHA256]
		if rec := w.recorded(t, k.ref); !bytes || rec != k.recorded {
			t.Errorf("%s: bytes kept %v, record %v, want bytes and record %v", k.why, bytes, rec, k.recorded)
		}
		grants, err := w.s.Files().UploadGrants(ctx, owner, k.ref.SHA256, time.Time{})
		must(t, err)
		if kept := len(grants) > 0; k.upload != kept {
			t.Errorf("%s: upload grant kept %v, want %v", k.why, kept, k.upload)
		}
	}
	pending, err := w.s.Library().PendingFiles(ctx, "", 100)
	must(t, err)
	if len(pending) != 0 {
		t.Errorf("%d files noted for deletion", len(pending))
	}
}

// looksUnused fills the server with files whose use is not on record.
func looksUnused(t *testing.T, w *fileWorld) []keptFile {
	t.Helper()
	// Grants first: preparing an upload drops the owner's expired ones.
	never := w.uploaded(t, "never confirmed")
	// Another server with its own database keeps this file in the same
	// storage; this one only ever signed an upload of it.
	other := w.uploaded(t, "of another server")

	id, postID := w.artifact(t, w.stored(t, "base"))
	torn, legacy, discarded := w.stored(t, "torn import"), w.stored(t, "old template image"), w.stored(t, "discarded draft")

	// An export taken while the artifact changed, and an upgrade from v0.1,
	// can both leave a version whose files are not on record as used.
	view, err := json.Marshal(map[string]any{"after": map[string]any{"file": legacy}})
	must(t, err)
	must(t, w.s.Library().CreatePost(ctx, &library.Post{ID: "p_unindexed", Owner: owner, ThreadID: id, Seq: 2, Title: "Imported",
		RetryID: "unindexed", CreatedAt: t0, Attachments: []library.Attachment{
			{Index: 0, File: &torn},
			{Index: 1, Template: "ui-change", Version: 1, Data: json.RawMessage(`{}`), View: view},
		}}))

	// Replies used to record the photo and not its preview.
	photo, preview := w.stored(t, "old photo"), w.uploaded(t, "old preview")
	photo.PreviewSHA256 = preview.SHA256
	must(t, w.s.Library().CreateReply(ctx, &library.Reply{ID: "r_old", Owner: owner, ThreadID: id, PostID: postID, Kind: "note",
		Files: []media.FileRef{photo}, CreatedAt: t0, Seq: 900}))

	d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "x", Files: []media.FileRef{discarded}})
	must(t, err)
	_, err = w.lib.DiscardDraft(ctx, owner, d.ID, 0)
	must(t, err)

	return []keptFile{
		{why: "torn import", ref: torn, recorded: true},
		{why: "template image from v0.1", ref: legacy, recorded: true},
		{why: "photo of an old reply", ref: photo, recorded: true},
		{why: "preview of an old reply", ref: preview, upload: true},
		{why: "discarded draft", ref: discarded, recorded: true},
		{why: "upload never confirmed", ref: never, upload: true},
		{why: "file of another database", ref: other, upload: true},
	}
}

// A file nothing used within a day of its upload is refused with a reason the
// apps know, and counts again once it was uploaded again.
func testUploadedAgain(t *testing.T, s Store) {
	w := newFileWorld(s)
	_, postID := w.artifact(t, w.stored(t, "base"))
	photo := w.uploaded(t, "waited")
	reply := func() error {
		_, err := w.lib.AddReply(ctx, owner, library.ReplyInput{PostID: postID, Kind: "note", Text: "see", Files: []media.FileRef{photo}})
		return err
	}
	w.clock.Advance(files.UploadGrantTTL + time.Minute)
	if err := reply(); !kernel.HasReason(err, kernel.ReasonNotUploaded) {
		t.Fatalf("a file that waited too long: %v", err)
	}
	if again := w.uploaded(t, "waited"); again != photo {
		t.Fatalf("uploaded again it is %+v, was %+v", again, photo)
	}
	must(t, reply())
}

// A photo reply records the photo's preview too, and is refused when that
// preview was never uploaded.
func testReplyPreviews(t *testing.T, s Store) {
	w := newFileWorld(s)
	id, postID := w.artifact(t, w.stored(t, "base"))
	reply := func(photo, preview media.FileRef) error {
		photo.PreviewSHA256 = preview.SHA256
		_, err := w.lib.AddReply(ctx, owner, library.ReplyInput{PostID: postID, Kind: "note", Text: "see", Files: []media.FileRef{photo}})
		return err
	}
	if err := reply(w.uploaded(t, "first"), picture("never uploaded")); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a preview that is not stored: %v", err)
	}
	replies, err := s.Library().ListReplies(ctx, owner, id)
	must(t, err)
	if len(replies) != 0 {
		t.Fatalf("a refused reply was stored: %+v", replies)
	}
	photo, preview := w.uploaded(t, "second"), w.uploaded(t, "second preview")
	must(t, reply(photo, preview))
	if !w.recorded(t, photo) || !w.recorded(t, preview) {
		t.Fatal("the photo or its preview is not on record")
	}
}
