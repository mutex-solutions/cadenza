package storetest

// Things that happen in the middle of a purge, an update or a deletion, and
// must not cost anyone a file or bring back what was removed.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func fileLossTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"PurgeLeavesUnheldFiles":      testPurgeLeavesUnheldFiles,
		"PurgeDuringImport":           testPurgeDuringImport,
		"PurgeUnrecordedLastUse":      testPurgeUnrecordedLastUse,
		"PurgeManyFiles":              testPurgeManyFiles,
		"PurgeKeepsEscaped":           testPurgeKeepsEscaped,
		"LateDelete":                  testLateDelete,
		"DeletedAccountFilesGo":       testDeletedAccountFilesGo,
		"UseDuringLastCheck":          testUseDuringLastCheck,
		"CopiesShareLastCheck":        testCopiesShareLastCheck,
		"LastCheckSearchesEveryone":   testLastCheckSearchesEveryone,
		"RemovedCopyStaysRemoved":     testRemovedCopyStaysRemoved,
		"RemovedCopyRefusesOldWrites": testRemovedCopyRefusesOldWrites,
	}
}

// dataOnly is a version with a filled template whose file only its data names:
// the view a purge and artifact_files go by doesn't.
func (w *fileWorld) dataOnly(t *testing.T, title string, refs ...media.FileRef) (id string) {
	t.Helper()
	id, _ = w.artifact(t, w.stored(t, title+" base"))
	shots := make([]map[string]any, len(refs))
	for i, ref := range refs {
		shots[i] = map[string]any{"file": ref}
	}
	must(t, w.s.Library().CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: id, Seq: 2, RetryID: title, CreatedAt: t0,
		Attachments: []library.Attachment{{Template: "sheet", Version: 1, Data: json.RawMessage(jsonText(map[string]any{"shots": shots}))}}}))
	return id
}

// A purge can't hold a file that has no record, so somebody may be storing it
// right then: the purge neither forgets it nor marks its bytes for deletion.
func testPurgeLeavesUnheldFiles(t *testing.T, s Store) {
	w := newFileWorld(s)
	held, unheld := w.stored(t, "held"), picture("no record")
	id := w.dataOnly(t, "Sheet", held, unheld)
	must(t, w.lib.Delete(ctx, owner, id))
	content, err := s.Library().FilesInContent(ctx, owner, []string{id})
	must(t, err)
	var gone []string
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		gone, err = r.PurgeArtifact(ctx, owner, id, content)
		return err
	}))
	if !slices.Contains(gone, held.SHA256) || slices.Contains(gone, unheld.SHA256) {
		t.Errorf("the purge forgot %v, want %s and not %s", gone, held.SHA256, unheld.SHA256)
	}
	pending, err := s.Library().PendingFiles(ctx, "", 10)
	must(t, err)
	if slices.Contains(pending, unheld.SHA256) {
		t.Error("the bytes of a file the purge did not hold are to be deleted")
	}
}

// afterSearch runs fn once a sweep has searched the content and before it
// purges.
type afterSearch struct {
	library.Store
	fn func()
}

func (a afterSearch) FilesInContent(c context.Context, o kernel.OwnerID, ids []string) (library.ContentFiles, error) {
	found, err := a.Store.FilesInContent(c, o, ids)
	a.fn()
	return found, err
}

// sheetExport are the rows of an artifact whose file only the data of a filled
// template names, from an export without the record of which file it uses.
func sheetExport(ref media.FileRef) map[string][]account.Row {
	return map[string][]account.Row{
		"threads": {{"id": "t_in", "owner_id": "o_x", "session_id": "", "machine_id": "", "title": "Imported", "status": "active", "author": "owner",
			"kind": "upload", "next_seq": 2, "created_at": 1, "updated_at": 1, "read_at": 1}},
		"posts": {{"id": "p_in", "owner_id": "o_x", "thread_id": "t_in", "seq": 1, "title": "Imported", "summary": "", "summary_html": "",
			"session_id": "", "retry_id": "owner:o_x:1", "created_at": 1}},
		"attachments": {{"post_id": "p_in", "idx": 0, "template": "sheet", "version": 1, "data": `{"shot":{"file":` + jsonText(ref) + `}}`,
			"view": "", "file": ""}},
		"files": {{"owner_id": "o_x", "sha256": ref.SHA256, "size": ref.Size, "type": ref.Type, "name": ref.Name, "created_at": 1}},
	}
}

// An import that commits after a sweep searched the content and before it
// purges: what it brought keeps its files, whatever is on record.
func testPurgeDuringImport(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.lastUseDeleted(t, "twice")
	sweeper := library.NewService(library.Deps{Files: w.files, Renderer: plainText{}, Clock: w.clock, Publisher: eventlog.NewBus(0),
		Store: afterSearch{s.Library(), func() { must(t, s.Archive().ImportRows(ctx, owner, nil, tablesOf(sheetExport(ref)))) }}})
	res, err := sweeper.Sweep(ctx)
	must(t, err)
	if res.Purged != 1 {
		t.Fatalf("purged %d, want 1", res.Purged)
	}
	w.wantKept(t, ref)
}

// A file goes with its last use, also when that use was never on record.
func testPurgeUnrecordedLastUse(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.stored(t, "only in data")
	must(t, w.lib.Delete(ctx, owner, w.dataOnly(t, "Sheet", ref)))
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	w.wantGone(t, ref)
}

// More files than one statement takes, on both sides of the lock.
func testPurgeManyFiles(t *testing.T, s Store) {
	w := newFileWorld(s)
	const many = 70_000
	first, last := w.stored(t, "first"), w.stored(t, "last")
	refs := make([]media.FileRef, 0, many+2)
	refs = append(refs, first)
	for i := range many {
		refs = append(refs, media.FileRef{SHA256: fmt.Sprintf("%064x", i+1), Size: 1, Type: media.TypePNG, Name: "x"})
	}
	refs = append(refs, last)
	shas := make([]string, len(refs))
	for i, ref := range refs {
		shas[i] = ref.SHA256
	}
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		missing, err := r.KeepFiles(ctx, owner, shas)
		if err == nil && (len(missing) != many || slices.Contains(missing, first.SHA256) || slices.Contains(missing, last.SHA256)) {
			t.Errorf("%d files without a record, want %d", len(missing), many)
		}
		return err
	}))
	must(t, w.lib.Delete(ctx, owner, w.dataOnly(t, "Sheet", refs...)))
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	w.wantGone(t, first, last)
}

// lateBlobs is storage that times out on a delete it will still carry out.
type lateBlobs struct{ *memBlobs }

func (lateBlobs) Delete(context.Context, string) error { return context.DeadlineExceeded }

// A delete that timed out and is carried out once the file is in use again:
// the next use finds the bytes gone and asks for them, instead of trusting
// the record.
func testLateDelete(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.lastUseDeleted(t, "late")
	late := newFileWorld(s)
	late.clock, late.blobs = w.clock, w.blobs
	late.files = files.NewService(s.Files(), lateBlobs{w.blobs}, w.clock)
	late.lib = late.library(late.files)
	if _, err := late.lib.Sweep(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a delete that timed out: %v", err)
	}
	w.again(t, ref)
	w.artifact(t, ref)
	w.sweep(t, 0)
	w.wantKept(t, ref)

	must(t, w.blobs.Delete(ctx, ref.SHA256))
	use := func() error {
		_, err := w.lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "again", Files: []media.FileRef{ref}, RetryID: "u"})
		return err
	}
	if err := use(); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("saved with a file whose bytes are gone: %v", err)
	}
	w.again(t, ref)
	must(t, use())
	w.sweep(t, 0)
	w.wantKept(t, ref)
}

// Files a deleted account leaves behind are deleted by a later sweep, whether
// storage couldn't be reached or the server stopped right after the deletion.
func testDeletedAccountFilesGo(t *testing.T, s Store) {
	w := newFileWorld(s)
	svc := account.NewService(account.Deps{Store: s.Account(), Clock: w.clock, Archive: s.Archive(), Blobs: readBlobs{w.blobs},
		Sweeper: files.NewDropper(s.Files(), lateBlobs{w.blobs}), Renderer: plainText{}})
	for name, remove := range map[string]func() error{
		"storage out of reach": func() error {
			_ = svc.DeleteSelf(ctx, owner, "ana@example.com") // whether it reports the storage is its own matter
			return nil
		},
		"server stopped": func() error {
			_, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: owner, Email: "ana@example.com", Role: account.RoleMember, Actor: owner})
			return err
		},
	} {
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: owner, Email: "ana@example.com", Role: account.RoleMember, CreatedAt: t0}))
		ref := w.stored(t, name)
		w.artifact(t, ref)
		must(t, remove())
		if w.recorded(t, ref) {
			t.Fatalf("%s: the account was not deleted", name)
		}
		w.sweep(t, 0)
		w.wantGone(t, ref)
	}
}

// beforeTx runs fn once, before the next transaction over sharing.
type beforeTx struct {
	sharing.Store
	fn func()
}

func (b *beforeTx) InTx(c context.Context, fn func(sharing.Repo) error) error {
	if then := b.fn; then != nil {
		b.fn = nil
		then()
	}
	return b.Store.InTx(c, fn)
}

// sentWorld is a canvas owner sent to o_peer, with a version newer than the
// copy.
type sentWorld struct {
	*fileWorld
	pic          media.FileRef
	artifact, id string // the original and the sent copy
	copyID       string
}

const peer = kernel.OwnerID("o_peer")

func newSentWorld(t *testing.T, s Store) *sentWorld {
	t.Helper()
	w := &sentWorld{fileWorld: newFileWorld(s)}
	w.pic = w.stored(t, "sent")
	var draft string
	w.artifact, draft = w.canvas(t, w.pic, w.pic)
	for who, handle := range map[kernel.OwnerID]string{owner: "sender", peer: "peer"} {
		must(t, s.Sharing().SaveProfile(ctx, sharingdomain.Profile{Owner: who, Handle: handle, WhoCanSend: sharingdomain.SendersApprove}))
	}
	must(t, s.Sharing().AddContact(ctx, peer, owner, t0))
	out, err := w.sharing(s.Sharing()).Send(ctx, owner, w.artifact, sharing.SendInput{To: "@peer"})
	must(t, err)
	w.id = out.ID
	sent, err := s.Sharing().GetSent(ctx, owner, w.id)
	must(t, err)
	w.copyID = sent.CopyID
	_, err = w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: draft})
	must(t, err)
	return w
}

func (w *sentWorld) sharing(st sharing.Store) *sharing.Service {
	return sharing.NewService(sharing.Deps{Store: st, Artifacts: w.lib, Files: w.files, Renderer: plainText{}, Clock: w.clock,
		Publisher: eventlog.NewBus(0), Accounts: publicMode{}})
}

// removeAll deletes the original with its copies.
func (w *sentWorld) removeAll(t *testing.T) {
	t.Helper()
	n, err := w.sharing(w.s.Sharing()).DeleteWithCopies(ctx, owner, w.artifact)
	must(t, err)
	if n != 1 {
		t.Fatalf("deleted with %d copies, want 1", n)
	}
}

// wantRemoved fails if the copy is back for the sender or the recipient.
func (w *sentWorld) wantRemoved(t *testing.T) {
	t.Helper()
	c, err := w.s.Sharing().GetCopy(ctx, w.copyID)
	must(t, err)
	sent, err := w.s.Sharing().ListActiveSent(ctx, owner, w.artifact)
	must(t, err)
	shared, err := w.sharing(w.s.Sharing()).Shared(ctx, peer, "")
	must(t, err)
	if !c.Removed() || len(sent) != 0 || len(shared.Items) != 0 {
		t.Fatalf("the copy is back: removed %v, %d sent, %d with the recipient", c.Removed(), len(sent), len(shared.Items))
	}
}

// Removing a copy while an update of it is under way: the update says the copy
// was removed and changes nothing.
func testRemovedCopyStaysRemoved(t *testing.T, s Store) {
	w := newSentWorld(t, s)
	late := w.sharing(&beforeTx{s.Sharing(), func() { w.removeAll(t) }})
	if _, err := late.UpdateCopy(ctx, owner, w.id); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an update of a copy removed meanwhile: %v", err)
	}
	w.wantRemoved(t)
}

// Writing a copy, or the record of a sent one, that was read before it was
// removed changes nothing. A copy on another server has only that record here.
func testRemovedCopyRefusesOldWrites(t *testing.T, s Store) {
	w := newSentWorld(t, s)
	c, err := s.Sharing().GetCopy(ctx, w.copyID)
	must(t, err)
	sent, err := s.Sharing().GetSent(ctx, owner, w.id)
	must(t, err)
	w.removeAll(t)
	if err := s.Sharing().UpdateCopy(ctx, c); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("writing a removed copy: %v", err)
	}
	if err := s.Sharing().UpdateSent(ctx, sent); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("writing a removed copy's record: %v", err)
	}
	w.wantRemoved(t)
}

// midUpdate runs fn once inside an update, right before it writes the copy.
type midUpdate struct {
	sharing.Store
	fn func()
}

func (m *midUpdate) InTx(c context.Context, fn func(sharing.Repo) error) error {
	return m.Store.InTx(c, func(r sharing.Repo) error { return fn(midUpdateRepo{r, m}) })
}

type midUpdateRepo struct {
	sharing.Repo
	m *midUpdate
}

func (r midUpdateRepo) UpdateCopy(c context.Context, copied *sharing.Copy) error {
	if then := r.m.fn; then != nil {
		r.m.fn = nil
		then()
	}
	return r.Repo.UpdateCopy(c, copied)
}

// RemoveDuringUpdate is RemovedCopyStaysRemoved with the removal committed
// inside the update's transaction, which needs more than one writer.
func RemoveDuringUpdate(t *testing.T, s Store) {
	w := newSentWorld(t, s)
	late := w.sharing(&midUpdate{s.Sharing(), func() { w.removeAll(t) }})
	if _, err := late.UpdateCopy(ctx, owner, w.id); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an update of a copy removed meanwhile: %v", err)
	}
	w.wantRemoved(t)
}

// PurgePastABadOne checks that an artifact whose deletion record can't be read
// (spoil breaks it) is reported and doesn't keep the others from being purged.
func PurgePastABadOne(t *testing.T, s Store, spoil func(id string) error) {
	w := newFileWorld(s)
	bad, good := w.stored(t, "bad"), w.stored(t, "good")
	badID, _ := w.artifact(t, bad)
	goodID, _ := w.artifact(t, good)
	must(t, w.lib.Delete(ctx, owner, badID))
	w.clock.Advance(1)
	must(t, w.lib.Delete(ctx, owner, goodID))
	must(t, spoil(badID))
	w.clock.Advance(library.DeleteGrace)
	res, err := w.lib.Sweep(ctx)
	if err == nil || res.Purged != 1 {
		t.Fatalf("sweep did %+v and reported %v, want one purged and the other reported", res, err)
	}
	w.wantGone(t, good)
	w.wantKept(t, bad)
}

// ReplyDuringAccountDeletion checks that a reply with a photo and the deletion
// of its account, each waiting for the other's rows, both end: wait returns
// once the deletion waits.
func ReplyDuringAccountDeletion(t *testing.T, s Store, wait func()) {
	w := newFileWorld(s)
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: owner, Email: "ana@example.com", Role: account.RoleMember, CreatedAt: t0}))
	accounts := w.accounts(s.Archive())
	ref := w.stored(t, "photo")
	_, post := w.artifact(t, ref)
	limited, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	deleted := make(chan error, 1)
	held := &heldThread{Store: s.Library(), then: func() {
		go func() { deleted <- accounts.DeleteSelf(limited, owner, "ana@example.com") }()
		wait()
	}}
	lib := library.NewService(library.Deps{Store: held, Clock: w.clock, Renderer: plainText{}, Publisher: eventlog.NewBus(0), Files: w.files})
	_, err := lib.AddReply(limited, owner, library.ReplyInput{PostID: post, Kind: "note", Text: "see", Files: []media.FileRef{ref}})
	if held.then != nil {
		t.Fatalf("the reply never held the artifact: %v", err)
	}
	if err != nil {
		t.Errorf("the reply: %v", err)
	}
	if err := <-deleted; err != nil {
		t.Errorf("the deletion: %v", err)
	}
	if w.recorded(t, ref) {
		t.Error("the account's file is still on record")
	}
}
