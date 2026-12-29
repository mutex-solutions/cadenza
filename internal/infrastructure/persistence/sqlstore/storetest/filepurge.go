package storetest

// A purge forgets a file only when nothing uses it: not something being
// published at that moment, nor something the server has no record of.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func filePurgeTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"PurgeAfterConfirm":    testPurgeAfterConfirm,
		"PurgeAfterCopyCheck":  testPurgeAfterCopyCheck,
		"PurgeKeepsUnrecorded": testPurgeKeepsUnrecorded,
		"PurgeLastUse":         testPurgeLastUse,
		"PurgeSharedInOneGo":   testPurgeSharedInOneGo,
		"PurgeLastDraft":       testPurgeLastDraft,
		"PurgeRacesUses":       testPurgeRacesUses,
		"PendingFilesGoOn":     testPendingFilesGoOn,
		"ImportIndexesFiles":   testImportIndexesFiles,
	}
}

// afterConfirm runs fn once a check found every file stored, before what is
// checked is saved.
type afterConfirm struct {
	*files.Service
	fn func()
}

func (a afterConfirm) ConfirmCopy(c context.Context, o kernel.OwnerID, refs []media.FileRef) (files.CopyReader, error) {
	read, err := a.Service.ConfirmCopy(c, o, refs)
	if err == nil {
		a.fn()
	}
	return read, err
}

func (a afterConfirm) Confirm(c context.Context, o kernel.OwnerID, refs []media.FileRef) error {
	if err := a.Service.Confirm(c, o, refs); err != nil {
		return err
	}
	a.fn()
	return nil
}

func (a afterConfirm) ConfirmWith(c context.Context, o kernel.OwnerID, refs []media.FileRef, store func(files.RecordFiles) error) error {
	return a.Service.ConfirmWith(c, o, refs, func(record files.RecordFiles) error {
		a.fn()
		return store(record)
	})
}

func (a afterConfirm) ConfirmAgent(c context.Context, o kernel.OwnerID, session string, refs []media.FileRef) error {
	if err := a.Service.ConfirmAgent(c, o, session, refs); err != nil {
		return err
	}
	a.fn()
	return nil
}

// lastUseDeleted is a stored file whose only artifact is due for its purge.
func (w *fileWorld) lastUseDeleted(t *testing.T, name string) media.FileRef {
	t.Helper()
	ref := w.stored(t, name)
	id, _ := w.artifact(t, ref)
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace)
	return ref
}

// again uploads a file's bytes anew, as a client does when told to.
func (w *fileWorld) again(t *testing.T, ref media.FileRef) {
	t.Helper()
	up, err := w.files.PrepareUpload(ctx, owner, []media.FileRef{ref})
	w.putAgain(t, ref, up, err)
}

// againAs is again by an agent's session.
func (w *fileWorld) againAs(t *testing.T, session string, ref media.FileRef) {
	t.Helper()
	up, err := w.files.PrepareAgentUpload(ctx, owner, session, []media.FileRef{ref})
	w.putAgain(t, ref, up, err)
}

func (w *fileWorld) putAgain(t *testing.T, ref media.FileRef, up files.UploadResponse, err error) {
	t.Helper()
	must(t, err)
	if len(up.Uploads) != 1 {
		t.Fatalf("a file that is gone needs no upload: %+v", up)
	}
	w.blobs.put(ref)
}

// Every way to use a stored file again, with a purge taking its last use
// between the check that it is stored and the save: the save is refused, and
// works once the file is uploaded again.
func testPurgeAfterConfirm(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	mID, sID := seed(t, s)
	actor := library.Actor{Owner: owner, SessionID: sID, MachineID: mID}
	thread, base := w.artifact(t, w.stored(t, "base"))
	canvas, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Kept", Body: "x"})
	must(t, err)
	uses := map[string]func(lib *library.Service, ref media.FileRef) error{
		"upload": func(lib *library.Service, ref media.FileRef) error {
			_, err := lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "again", Files: []media.FileRef{ref}, RetryID: "u"})
			return err
		},
		"new draft": func(lib *library.Service, ref media.FileRef) error {
			_, err := lib.SaveDraft(ctx, owner, library.DraftInput{Title: "again", Files: []media.FileRef{ref}})
			return err
		},
		"draft": func(lib *library.Service, ref media.FileRef) error {
			_, err := lib.SaveDraft(ctx, owner, library.DraftInput{ID: canvas.ID, Title: "again", Files: []media.FileRef{ref}})
			return err
		},
		"reply": func(lib *library.Service, ref media.FileRef) error {
			_, err := lib.AddReply(ctx, owner, library.ReplyInput{PostID: base, Kind: librarydomain.ReplyNote, Text: "see", Files: []media.FileRef{ref}})
			return err
		},
		"comment of a send": func(lib *library.Service, ref media.FileRef) error {
			_, err := lib.SendAnswers(ctx, owner, thread, library.SendAnswersInput{SendID: "send-0001",
				Comments: []library.QueuedComment{{PostID: base, Kind: librarydomain.ReplyNote, Text: "see", Files: []media.FileRef{ref}}}})
			return err
		},
		"opened file": func(lib *library.Service, ref media.FileRef) error {
			_, err := lib.Import(ctx, owner, library.Imported{Title: "again", Files: []media.FileRef{ref}})
			return err
		},
		"agent's post": func(lib *library.Service, ref media.FileRef) error {
			must(t, s.Files().RecordUpload(ctx, owner, ref.SHA256, sID, t0))
			_, err := lib.Show(ctx, actor, library.ShowInput{NewThread: true, Title: "again", RetryID: "a",
				Attachments: []library.AttachmentInput{{File: &ref}}})
			return err
		},
	}
	for name, use := range uses {
		ref := w.lastUseDeleted(t, name)
		racing := w.library(afterConfirm{w.files, func() { w.sweep(t, 1) }})
		if err := use(racing, ref); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: saved with a file that is gone: %v (recorded %v)", name, err, w.recorded(t, ref))
			continue
		}
		if name == "agent's post" {
			w.againAs(t, sID, ref)
		} else {
			w.again(t, ref)
		}
		if err := use(w.lib, ref); err != nil {
			t.Errorf("%s: after uploading again: %v", name, err)
			continue
		}
		w.sweep(t, 0)
		w.wantKept(t, ref)
	}
}

// publicMode is the accounts of a server that takes public copies, any number
// in an hour.
type publicMode struct{ sharing.Accounts }

func (publicMode) Limits(kernel.OwnerID) kernel.AccountLimits { return kernel.DefaultLimits(true) }
func (publicMode) Public() bool                               { return true }
func (publicMode) Suspended(kernel.OwnerID) bool              { return false }
func (publicMode) Get(_ context.Context, id kernel.OwnerID) (*account.Account, error) {
	return &account.Account{ID: id}, nil
}

// A copy sent to a person keeps its files, so it is refused once one is gone.
func testPurgeAfterCopyCheck(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.lastUseDeleted(t, "copied")
	k := &sharingdomain.HostKey{ID: "hk_1", Owner: owner}
	in := sharing.IncomingCopy{Audience: sharingdomain.AudiencePublic, Content: sharing.CopyContent{Title: "copy", Version: 1,
		Post: library.PostView{Attachments: []library.AttachmentView{{File: &ref}}}}}
	over := func(f sharing.Files) *sharing.Service {
		return sharing.NewService(sharing.Deps{Store: s.Sharing(), Files: f, Renderer: plainText{}, Clock: w.clock,
			Publisher: eventlog.NewBus(0), Accounts: publicMode{}})
	}
	if _, err := over(afterConfirm{w.files, func() { w.sweep(t, 1) }}).Receive(ctx, k, in); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a copy was made with a file that is gone: %v", err)
	}
	w.again(t, ref)
	_, err := over(w.files).Receive(ctx, k, in)
	must(t, err)
	w.wantKept(t, ref)
}

// Files of live content the server has no record of using, each also in an
// artifact that is purged: the content keeps them.
func testPurgeKeepsUnrecorded(t *testing.T, s Store) {
	w := newFileWorld(s)
	var used []media.FileRef
	for _, k := range looksUnused(t, w) {
		if k.recorded && k.why != "discarded draft" {
			used = append(used, k.ref)
		}
	}
	if len(used) != 3 {
		t.Fatalf("%d files in use without a record, want 3", len(used))
	}
	id, _ := w.artifact(t, used...)
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	w.wantKept(t, used...)
}

// Content without a record keeps its file only while it is there itself.
func testPurgeLastUse(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.stored(t, "twice")
	first, _ := w.artifact(t, ref)
	second, _ := w.artifact(t, w.stored(t, "other"))
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: "p_unrecorded", Owner: owner, ThreadID: second, Seq: 2, RetryID: "unrecorded",
		CreatedAt: t0, Attachments: []library.Attachment{{File: &ref}}}))
	must(t, w.lib.Delete(ctx, owner, second))
	w.clock.Advance(time.Hour)
	must(t, w.lib.Delete(ctx, owner, first))
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 2)
	w.wantGone(t, ref)
}

// Two artifacts with one file, both due in the same sweep: it goes with the last.
func testPurgeSharedInOneGo(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.stored(t, "shared")
	for range 2 {
		id, _ := w.artifact(t, ref)
		must(t, w.lib.Delete(ctx, owner, id))
	}
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 2)
	w.wantGone(t, ref)
}

// A file only a deleted canvas's draft still has goes with the canvas, its
// preview too.
func testPurgeLastDraft(t *testing.T, s Store) {
	w := newFileWorld(s)
	posted, drafted, preview := w.stored(t, "posted"), w.stored(t, "drafted"), w.stored(t, "preview")
	drafted.PreviewSHA256 = preview.SHA256
	id, _ := w.canvas(t, posted, drafted)
	other, _ := w.artifact(t, drafted)
	must(t, w.lib.Delete(ctx, owner, other))
	w.clock.Advance(time.Hour)
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace - time.Hour)
	w.sweep(t, 1)
	w.wantKept(t, posted, drafted, preview)
	w.clock.Advance(time.Hour)
	w.sweep(t, 1)
	w.wantGone(t, posted, drafted, preview)
}

// The files to delete come in order, from after the one named, and the last
// one is followed by none.
func testPendingFilesGoOn(t *testing.T, s Store) {
	w := newFileWorld(s)
	refs := []media.FileRef{w.stored(t, "a"), w.stored(t, "b"), w.stored(t, "c"), w.stored(t, "d")}
	id, _ := w.artifact(t, refs...)
	must(t, w.lib.Delete(ctx, owner, id))
	content, err := s.Library().FilesInContent(ctx, owner, []string{id})
	must(t, err)
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		_, err := r.PurgeArtifact(ctx, owner, id, content)
		return err
	}))
	all, err := s.Library().PendingFiles(ctx, "", 10)
	must(t, err)
	if len(all) != len(refs) || !slices.IsSorted(all) {
		t.Fatalf("all: %v", all)
	}
	for after, want := range map[string][]string{"": all[:1], all[1]: all[2:3], all[3]: {}} {
		got, err := s.Library().PendingFiles(ctx, after, 1)
		must(t, err)
		if !slices.Equal(got, want) {
			t.Errorf("after %q: %v, want %v", after, got, want)
		}
	}
}

// Purges and new uses of the same files at once: every use that was saved
// still has its file, whichever came first.
func testPurgeRacesUses(t *testing.T, s Store) {
	w := newFileWorld(s)
	refs := make([]media.FileRef, 12)
	for i := range refs {
		refs[i] = w.stored(t, string(rune('a'+i)))
		id, _ := w.artifact(t, refs[i], refs[0])
		must(t, w.lib.Delete(ctx, owner, id))
	}
	w.clock.Advance(library.DeleteGrace)
	errs := make([]error, raceCalls)
	parallel(func(i int) {
		pair := []media.FileRef{refs[i%len(refs)], refs[(i+5)%len(refs)]}
		switch i % 4 {
		case 0:
			_, errs[i] = w.lib.Sweep(ctx)
		case 1:
			_, errs[i] = w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "d", Files: pair})
		default:
			_, errs[i] = w.lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "u", Files: pair})
		}
	})
	for i, err := range errs {
		if err != nil && (i%4 == 0 || !kernel.Is(err, kernel.KindInvalid)) {
			t.Errorf("call %d: %v", i, err)
		}
	}
	_, err := w.lib.Sweep(ctx)
	must(t, err)
	kept := 0
	for table, rows := range export(t, s, owner) {
		if table != "attachments" && table != "drafts" {
			continue
		}
		for _, r := range rows {
			for _, ref := range refs {
				file, _ := r["file"].(string)
				list, _ := r["files"].(string)
				if bytes.Contains([]byte(file+list), []byte(ref.SHA256)) {
					w.wantKept(t, ref)
					kept++
				}
			}
		}
	}
	t.Logf("%d saved uses", kept)
}

// An export without the record of which artifact uses which file, as one taken
// while an artifact was deleted: the import makes the record, and the file
// outlives another artifact with it.
func testImportIndexesFiles(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref, photo, preview := picture("imported"), picture("photo"), picture("its preview")
	photo.PreviewSHA256 = preview.SHA256
	rows := map[string][]account.Row{
		"threads": {{"id": "t_in", "owner_id": "o_x", "session_id": "", "machine_id": "", "title": "Imported", "status": "active", "author": "owner",
			"kind": "upload", "next_seq": 2, "created_at": 1, "updated_at": 1, "read_at": 1}},
		"posts": {{"id": "p_in", "owner_id": "o_x", "thread_id": "t_in", "seq": 1, "title": "Imported", "summary": "", "summary_html": "",
			"session_id": "", "retry_id": "owner:o_x:1", "created_at": 1}},
		"attachments": {{"post_id": "p_in", "idx": 0, "template": "", "version": 0, "data": "", "view": "", "file": jsonText(ref)}},
		"replies": {{"id": "r_in", "owner_id": "o_x", "thread_id": "t_in", "post_id": "p_in", "question_id": "", "session_id": "", "kind": "note",
			"choice": "", "text": "see", "verdict": "", "spot": "", "files": jsonText([]media.FileRef{photo}), "extra": "", "seq": 1,
			"created_at": 1, "agent_reply": ""}},
	}
	for _, f := range []media.FileRef{ref, photo, preview} {
		rows["files"] = append(rows["files"], account.Row{"owner_id": "o_x", "sha256": f.SHA256, "size": f.Size, "type": f.Type, "name": f.Name, "created_at": 1})
		w.blobs.objs[f.SHA256] = f.Size
	}
	must(t, s.Archive().ImportRows(ctx, owner, nil, tablesOf(rows)))
	for _, f := range []media.FileRef{ref, photo, preview} {
		ths, err := s.Library().FileThreads(ctx, pv1, f.SHA256, "", 10)
		must(t, err)
		if len(ths) != 1 || ths[0].ID != "t_in" {
			t.Errorf("%s is on record for %+v, want t_in", f.Name, ths)
		}
	}
	id, _ := w.artifact(t, ref, photo)
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	w.wantKept(t, ref, photo, preview)
}

func jsonText(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// midExport runs fn when an export has passed its versions and not yet its files.
type midExport struct {
	account.Archive
	fn func()
}

func (m *midExport) Export(c context.Context, o kernel.OwnerID, row func(string, account.Row) error, people func(account.Row) error) error {
	return m.Archive.Export(c, o, func(table string, r account.Row) error {
		if table == "files" && m.fn != nil {
			m.fn()
			m.fn = nil
		}
		return row(table, r)
	}, people)
}

// readBlobs is memBlobs for an export and an import, with made-up bytes.
type readBlobs struct{ *memBlobs }

func (readBlobs) ReadBlob(_ context.Context, sha string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewBufferString("123456789")), nil
}

// An import stores several files at a time, so the write takes the lock.
func (b readBlobs) WriteBlob(_ context.Context, sha string, size int64, r io.Reader) error {
	b.mu.Lock()
	b.objs[sha] = size
	b.mu.Unlock()
	_, err := io.Copy(io.Discard, r)
	return err
}

// ExportSnapshot checks that an artifact deleted while an export runs is in it whole, and
// lives on with its file where the export is imported. It needs stores that
// write while they read, so SQLite runs it on a file.
func ExportSnapshot(t *testing.T, open func(t *testing.T) Store) {
	from := newFileWorld(open(t))
	ref := from.stored(t, "123456789")
	id, _ := from.artifact(t, ref)
	must(t, from.s.Account().CreateAccount(ctx, &account.Account{ID: owner, Email: "ana@example.com", Role: account.RoleMember, CreatedAt: t0}))
	mid := &midExport{from.s.Archive(), func() { must(t, from.lib.Delete(ctx, owner, id)) }}
	var out bytes.Buffer
	must(t, from.accounts(mid).Export(ctx, owner, &out))
	if mid.fn != nil {
		t.Fatal("nothing was deleted during the export")
	}
	zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	must(t, err)
	if !slices.ContainsFunc(zr.File, func(f *zip.File) bool { return f.Name == "tables/artifact_files.jsonl" }) {
		t.Error("the export has the artifact and not which files it uses")
	}

	to := newFileWorld(open(t))
	to.member(t)
	_, err = to.accounts(to.s.Archive()).Import(ctx, owner, "", bytes.NewReader(out.Bytes()), int64(out.Len()))
	must(t, err)
	other, _ := to.artifact(t, ref)
	must(t, to.lib.Delete(ctx, owner, other))
	to.clock.Advance(library.DeleteGrace)
	to.sweep(t, 1)
	to.wantKept(t, ref)
}
