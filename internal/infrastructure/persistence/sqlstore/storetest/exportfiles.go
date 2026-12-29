package storetest

// An export whose files are damaged or have no record: what it says of them,
// and that the rest can still be imported.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func exportFileTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ExportDamagedFile":     testExportDamagedFile,
		"ExportUnrecordedFiles": testExportUnrecordedFiles,
		"ExportTwiceWithOneID":  testExportTwiceWithOneID,
		"DeleteDuringExport":    testDeleteDuringExport,
		"ExportOverTheLimits":   testExportOverTheLimits,
	}
}

// byteBlobs is file storage in memory that holds the bytes themselves. It runs
// before, once, when a file is first read.
type byteBlobs struct {
	mu     sync.Mutex // an import stores several files at a time
	objs   map[string]string
	before func()
}

func (b *byteBlobs) ReadBlob(_ context.Context, sha string) (io.ReadCloser, error) {
	if then := b.before; then != nil {
		b.before = nil
		then()
	}
	b.mu.Lock()
	text, ok := b.objs[sha]
	b.mu.Unlock()
	if !ok {
		return nil, kernel.NotFound("file %s is not stored", sha)
	}
	return io.NopCloser(strings.NewReader(text)), nil
}

func (b *byteBlobs) WriteBlob(_ context.Context, sha string, _ int64, r io.Reader) error {
	text, err := io.ReadAll(r)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err == nil {
		b.objs[sha] = string(text)
	}
	return err
}

func (b *byteBlobs) Stat(_ context.Context, sha string) (int64, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	text, ok := b.objs[sha]
	return int64(len(text)), ok, nil
}

// member makes owner an account that may delete itself.
func (w *fileWorld) member(t *testing.T) {
	t.Helper()
	must(t, w.s.Account().CreateAccount(ctx, &account.Account{ID: owner, Email: "ana@example.com", Role: account.RoleMember, CreatedAt: t0}))
}

func (w *fileWorld) accountsOver(b account.Blobs) *account.Service {
	return account.NewService(account.Deps{Store: w.s.Account(), Clock: w.clock, Archive: w.s.Archive(), Blobs: b,
		Sweeper: files.NewDropper(w.s.Files(), w.blobs), Renderer: plainText{}})
}

// moved exports the account through from, deletes it and imports the file into
// a new one, whose storage it returns.
func (w *fileWorld) moved(t *testing.T, from account.Blobs) (account.ExportStatus, account.ImportOutput, *byteBlobs) {
	t.Helper()
	svc := w.accountsOver(from)
	var out bytes.Buffer
	must(t, svc.ExportAs(ctx, owner, "move", &out))
	must(t, svc.DeleteSelf(ctx, owner, "ana@example.com"))
	w.member(t)
	to := &byteBlobs{objs: map[string]string{}}
	in, err := w.accountsOver(to).Import(ctx, owner, "", bytes.NewReader(out.Bytes()), int64(out.Len()))
	must(t, err)
	return svc.ExportStatus(owner, "move"), in, to
}

func testExportDamagedFile(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	good, bad := w.stored(t, "good"), w.stored(t, "bad file")
	for i, damaged := range []string{"bad", "", "bad fill", "bad file and more"} {
		id, _ := w.artifact(t, good, bad)
		st, in, to := w.moved(t, &byteBlobs{objs: map[string]string{good.SHA256: "good", bad.SHA256: damaged}})
		if want := (account.ExportStatus{State: account.ExportDone, Files: 1, Missing: 1}); st != want {
			t.Errorf("%q: the export says %+v, want %+v", damaged, st, want)
		}
		if in.Artifacts != 1 || in.Files != 1 || in.Missing != 1 {
			t.Errorf("%q: the import says %+v", damaged, in)
		}
		if len(to.objs) != 1 || to.objs[good.SHA256] != "good" || w.recorded(t, bad) {
			t.Errorf("%q: stored %v, the damaged file on record: %v", damaged, to.objs, w.recorded(t, bad))
		}
		posts, err := s.Library().ListPosts(ctx, owner, id)
		must(t, err)
		if a := posts[0].Attachments; len(a) != 1 || a[0].File.SHA256 != good.SHA256 {
			t.Errorf("%q: the version has %+v, want only the good file", damaged, a)
		}
		// The next round starts from both files again.
		must(t, w.accountsOver(to).DeleteSelf(ctx, owner, "ana@example.com"))
		if i < 3 {
			w.member(t)
			good, bad = w.stored(t, "good"), w.stored(t, "bad file")
		}
	}
}

// A library with more in it than an artifact can have now, stored before that
// was counted, still opens and exports. The import takes that export: it keeps
// what fits and says what it left out. An opened drawing keeps all its photos.
func testExportOverTheLimits(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	good, scene := w.stored(t, "good"), w.stored(t, "scene")
	many, _ := w.artifact(t, good)
	opened, _ := w.artifact(t, good)
	filled, drawn := overTheLimits(good, scene)
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		for id, atts := range map[string][]library.Attachment{many: filled, opened: drawn} {
			for i := range atts {
				atts[i].Index = i
			}
			if err := r.CreatePost(ctx, &library.Post{ID: "p_" + id, Owner: owner, ThreadID: id, Seq: 2, RetryID: "more_" + id, CreatedAt: t0, Attachments: atts}); err != nil {
				return err
			}
		}
		return nil
	}))
	latest := func(id string) []library.Attachment {
		t.Helper()
		p, err := s.Library().LatestPost(ctx, owner, id)
		must(t, err)
		return p.Attachments
	}
	if a := latest(many); len(a) != 30 || len(a[0].Template) < 100_000 {
		t.Fatalf("stored %d attachments", len(a))
	}
	_, in, _ := w.moved(t, &byteBlobs{objs: map[string]string{good.SHA256: "good", scene.SHA256: "scene"}})
	if in.Artifacts != 2 || in.Files != 2 || in.Missing != 0 || len(in.LeftOut) != 1 || in.LeftOut[0].Kind != "attachments" {
		t.Errorf("the import says %+v", in)
	}
	if n := len(latest(opened)); n != 22 {
		t.Errorf("an opened drawing has %d files, want 22", n)
	}
	wantWithinLimits(t, latest(many), good.SHA256)
}

// overTheLimits are the attachments of a version with too many, too long names
// and too many pictures on its pages, and those of an opened drawing.
func overTheLimits(good, scene media.FileRef) (filled, drawn []library.Attachment) {
	image := good
	image.Type = media.TypePNG
	scene.Type, scene.Name = media.TypeOctetStream, "map.excalidraw"
	long := "a\u202e" + strings.Repeat("n", 100_000)
	slots, names := make([]template.ViewSlot, 25), make([]string, 25)
	for i := range slots {
		names[i] = fmt.Sprintf("s%d", i)
		slots[i] = template.ViewSlot{Name: names[i], Block: template.BlockImage, Label: "P", Value: map[string]any{"file": image}}
	}
	views := []string{
		jsonText(template.View{Template: long, Version: 1, Slots: []template.ViewSlot{{Name: long, Block: template.BlockText, Value: map[string]any{"md": "beside"}}}}),
		jsonText(template.View{Template: "book", Version: 1, Slots: slots, Pages: []template.Page{
			{ID: "a", Title: "A", Slots: names[:10]}, {ID: "b", Title: "B", Slots: names[10:]}}}),
	}
	filled = []library.Attachment{{Template: long, Version: 1, Data: []byte(`{}`), View: []byte(views[0])},
		{Template: "book", Version: 1, Data: []byte(`{}`), View: []byte(views[1])}}
	drawn = []library.Attachment{{File: &image}, {File: &scene}}
	for len(filled) < 30 {
		filled = append(filled, library.Attachment{File: &image})
	}
	for len(drawn) < 22 {
		drawn = append(drawn, library.Attachment{File: &image})
	}
	return filled, drawn
}

func wantWithinLimits(t *testing.T, a []library.Attachment, sha string) {
	t.Helper()
	if len(a) != library.MaxAttachments {
		t.Fatalf("%d attachments, want %d", len(a), library.MaxAttachments)
	}
	for i, want := range []string{"beside", "This part is too large to show here."} {
		view := string(a[i].View)
		if err := template.CheckBounds(a[i].View); err != nil || !strings.Contains(view, want) || strings.Contains(view+a[i].Template, "\u202e") {
			t.Errorf("filled template %d: %v, %.300s", i, err, view)
		}
	}
	if n := strings.Count(string(a[1].View), sha); n != template.MaxPagedFiles {
		t.Errorf("%d pictures on the pages, want %d", n, template.MaxPagedFiles)
	}
	if n := len(a[0].Template); n > template.MaxShortChars {
		t.Errorf("a template name of %d characters", n)
	}
}

// Files that rows name and the server has no record of, as older versions
// could leave them: the export counts them, and an import drops the names, so a
// draft can be published again.
func testExportUnrecordedFiles(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	good := w.stored(t, "good")
	id, postID := w.artifact(t, good)
	inData, inView, inReply, inDraft, onlyListed := picture("in data"), picture("in view"), picture("in reply"), picture("in draft"), picture("listed")
	inReply.PreviewSHA256 = picture("in reply's preview").SHA256
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		if err := r.CreatePost(ctx, &library.Post{ID: "p_gap", Owner: owner, ThreadID: id, Seq: 2, RetryID: "gap", CreatedAt: t0,
			Attachments: []library.Attachment{{Template: "sheet", Version: 1, Data: []byte(`{"shot":{"file":` + jsonText(inData) + `}}`),
				View: []byte(`{"template":"sheet","version":1,"slots":[{"name":"pic","block":"image","value":{"file":` + jsonText(inView) + `}}]}`)}}}); err != nil {
			return err
		}
		if err := r.CreateReply(ctx, &library.Reply{ID: "r_gap", Owner: owner, ThreadID: id, PostID: postID, Kind: "note",
			Files: []media.FileRef{inReply}, CreatedAt: t0, Seq: 900}); err != nil {
			return err
		}
		return r.CreateDraft(ctx, &library.Draft{ID: "d_gap", Owner: owner, Title: "Gap", Body: "text",
			Files: []media.FileRef{inDraft}, CreatedAt: t0, UpdatedAt: t0})
	}))
	must(t, s.Archive().ImportRows(ctx, owner, nil, tablesOf(map[string][]account.Row{
		"artifact_files": {{"owner_id": "o_x", "sha256": onlyListed.SHA256, "thread_id": id}}})))
	st, in, _ := w.moved(t, &byteBlobs{objs: map[string]string{good.SHA256: "good"}})
	if want := (account.ExportStatus{State: account.ExportDone, Files: 1, Missing: 6}); st != want {
		t.Errorf("the export says %+v, want %+v", st, want)
	}
	if in.Files != 1 || in.Missing != 6 {
		t.Errorf("the import says %+v, want 1 file and 6 missing", in)
	}
	drafts, err := w.lib.Drafts(ctx, owner)
	must(t, err)
	if len(drafts.Drafts) != 1 {
		t.Fatalf("the import brought %d drafts, want 1", len(drafts.Drafts))
	}
	d, err := w.lib.Draft(ctx, owner, drafts.Drafts[0].ID)
	must(t, err)
	if d.Body != "text" || len(d.Files) != 0 {
		t.Errorf("the draft is %+v, want its text without the lost picture", d)
	}
	_, err = w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision})
	must(t, err)
}

// A second download with the same id, in which a file is missing, ends before
// the first: the first doesn't report for it.
func testExportTwiceWithOneID(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	ref := w.stored(t, "photo")
	w.artifact(t, ref)
	blobs := &byteBlobs{objs: map[string]string{ref.SHA256: "photo"}}
	svc := w.accountsOver(blobs)
	var seen []account.ExportStatus
	see := func() { seen = append(seen, svc.ExportStatus(owner, "same")) }
	blobs.before = func() {
		delete(blobs.objs, ref.SHA256)
		must(t, svc.ExportAs(ctx, owner, "same", io.Discard))
		see()
		blobs.objs[ref.SHA256] = "photo"
	}
	must(t, svc.ExportAs(ctx, owner, "same", io.Discard))
	see()
	second := account.ExportStatus{State: account.ExportDone, Missing: 1}
	if !slices.Equal(seen, []account.ExportStatus{second, second}) {
		t.Fatalf("the last download is %+v, want %+v both times", seen, second)
	}
}

// Deleting your account waits for the export you made first: a deletion asked
// for while the first file is read changes nothing, and the export has every file.
func testDeleteDuringExport(t *testing.T, s Store) {
	w := newFileWorld(s)
	w.member(t)
	one, two := w.stored(t, "one"), w.stored(t, "two")
	w.artifact(t, one, two)
	blobs := &byteBlobs{objs: map[string]string{one.SHA256: "one", two.SHA256: "two"}}
	svc := account.NewService(account.Deps{Store: s.Account(), Clock: w.clock, Archive: s.Archive(), Blobs: blobs, Sweeper: droppedFrom{blobs}})
	release, err := svc.StartExport(owner, "first")
	must(t, err)
	blobs.before = func() {
		if err := svc.DeleteSelf(ctx, owner, "ana@example.com"); !kernel.Is(err, kernel.KindConflict) {
			t.Errorf("deleting the account during its export: %v, want a conflict", err)
		}
	}
	must(t, svc.ExportAs(ctx, owner, "first", io.Discard))
	if st, want := svc.ExportStatus(owner, "first"), (account.ExportStatus{State: account.ExportDone, Files: 2}); st != want {
		t.Errorf("the export says %+v, want %+v", st, want)
	}
	release()
	must(t, svc.DeleteSelf(ctx, owner, "ana@example.com"))
	if len(blobs.objs) != 0 {
		t.Errorf("the deleted account's files are still stored: %v", blobs.objs)
	}
}

// droppedFrom deletes the files of a deleted account from byteBlobs.
type droppedFrom struct{ b *byteBlobs }

func (d droppedFrom) LockFiles([]string) func() { return func() {} }

func (d droppedFrom) LockRoom(kernel.OwnerID) func() { return func() {} }

func (d droppedFrom) Settled(context.Context, ...string) error { return nil }

func (d droppedFrom) DropUnused(_ context.Context, shas []string) error {
	for _, sha := range shas {
		delete(d.b.objs, sha)
	}
	return nil
}
