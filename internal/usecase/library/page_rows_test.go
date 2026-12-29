package library_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// rowsFixture is an agent's ui-change post, an image+PDF upload an agent
// asks to read, and a canvas granted to that agent's session.
type rowsFixture struct {
	*fixture
	postID, uploadID, canvasID string
	img, pdf                   media.FileRef
}

func newRowsFixture(t *testing.T) *rowsFixture {
	f := &rowsFixture{fixture: setup(t)}
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	must(t, err)
	f.img = f.Upload("shot.webp", media.TypeWebP, []byte("pixels"))
	f.pdf = f.Upload("notes.pdf", media.TypePDF, []byte("%PDF-1"))
	up, err := f.Library.Upload(ctx, f.owner, library.UploadArtifactInput{Files: []media.FileRef{f.img, f.pdf}, RetryID: "u1"})
	must(t, err)
	c := f.canvas(t, "Plan", "body")
	_, mac := f.Session(t, f.Machine(t, "macbook"), "mac-1")
	_, err = f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: c.ArtifactID, Scope: permissiondomain.ScopeSession,
		SubjectID: mac.SessionID})
	must(t, err)
	_, err = f.Library.RequestAccess(ctx, mac, up.ArtifactID, "to read it", false)
	must(t, err)
	f.postID, f.uploadID, f.canvasID = show.ThreadID, up.ArtifactID, c.ArtifactID
	return f
}

func (f *rowsFixture) items(t *testing.T) map[string]library.Item {
	t.Helper()
	out := map[string]library.Item{}
	for _, it := range f.page(t, library.Query{}).Items {
		out[it.ID] = it
	}
	return out
}

// Library rows say what each artifact is (template, files, canvas
// version), show an image upload small, and say who can read it and which
// agent asks for what.
func TestLibraryRowExtras(t *testing.T) {
	f := newRowsFixture(t)
	items := f.items(t)
	post, upload, cv := items[f.postID], items[f.uploadID], items[f.canvasID]
	if post.Template != "ui-change" || post.Access == nil || post.Access.Mode != library.AccessMachine || post.Access.Machine != "vm-03" {
		t.Fatalf("agent post: %+v / %+v", post.RowExtras, post.Access)
	}
	if upload.Files == nil || upload.Files.Count != 2 || upload.Files.Ext != "webp" || upload.Files.Size != f.img.Size+f.pdf.Size ||
		upload.ThumbURL == "" || upload.WantsRead != "claude-code" || upload.Access.Mode != library.AccessOnlyYou {
		t.Fatalf("upload: %+v / %+v / %+v", upload.RowExtras, upload.Files, upload.Access)
	}
	checkCanvasRow(t, cv)
}

// A post of plain files is named by them and shows its first image, and a
// post that asks for review says so until it is answered.
func TestLibraryRowsOfFilePostsAndReviews(t *testing.T) {
	f := newRowsFixture(t)
	shot := f.UploadAs(t, f.a, "after.png", media.TypePNG, []byte("png"))
	file := shot
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "After", RetryID: "r2", Review: true,
		Attachments: []library.AttachmentInput{{File: &file}}})
	must(t, err)
	items := f.items(t)
	got := items[show.ThreadID]
	if got.Files == nil || got.Files.Count != 1 || got.Files.Ext != "png" || got.ThumbURL == "" || !got.WantsOK {
		t.Fatalf("file post: %+v / %+v", got.RowExtras, got.Files)
	}
	if tmpl := items[f.postID]; tmpl.Files != nil || tmpl.ThumbURL != "" || tmpl.WantsOK {
		t.Fatalf("template post: %+v", tmpl.RowExtras)
	}
}

// A row calls a file what its card does: an ending counts when it has a letter.
func TestLibraryRowNamesAFileByItsEnding(t *testing.T) {
	f := newRowsFixture(t)
	for _, c := range []struct{ name, typ, ext string }{
		{"notes.MD", media.TypeOctetStream, "md"},
		{"song.mp3", media.TypeOctetStream, "mp3"},
		{"report.2026", media.TypeOctetStream, "file"},
		{"Kế hoạch v1.5", media.TypeOctetStream, "file"},
		{"notes.md (old)", media.TypeOctetStream, "file"},
		{"scan", media.TypePDF, "pdf"},
		{"scan 1.2", media.TypePDF, "pdf"},
	} {
		up := uploadWith(t, f.fixture, f.Upload(c.name, c.typ, []byte(c.name)), library.UploadArtifactInput{Title: c.name, Rule: permissiondomain.RuleFollow})
		eq(t, c.name, f.items(t)[up.ArtifactID].Files.Ext, c.ext)
	}
}

// A row shows an image's small preview, not the image itself, when it has one.
func TestLibraryRowThumbIsThePreview(t *testing.T) {
	f := newRowsFixture(t)
	pre := f.UploadAs(t, f.a, "preview.webp", media.TypeWebP, []byte("small"))
	shot := f.UploadAs(t, f.a, "big.png", media.TypePNG, []byte("big png"))
	shot.PreviewSHA256 = pre.SHA256
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Shot", RetryID: "r3", Attachments: []library.AttachmentInput{{File: &shot}}})
	must(t, err)
	if got := f.items(t)[show.ThreadID].ThumbURL; !strings.Contains(got, pre.SHA256) || strings.Contains(got, shot.SHA256) {
		t.Fatalf("thumb %q, want the preview %s", got, pre.SHA256)
	}
}

func checkCanvasRow(t *testing.T, cv library.Item) {
	t.Helper()
	if cv.CanvasVersion == nil || *cv.CanvasVersion != 1 || cv.Access.Grants != 1 || cv.Access.FirstGrant != "Claude Code" {
		t.Fatalf("canvas: %+v / %+v", cv.RowExtras, cv.Access)
	}
}

// The access line follows the rule first, then the level.
func TestLibraryRowAccessModes(t *testing.T) {
	f := newRowsFixture(t)
	must(t, f.Permission.SetArtifactAccess(ctx, f.owner, f.postID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents}))
	f.setLevel(t, permissiondomain.LevelOwnWork)
	other := f.post(t, "Other")
	items := f.items(t)
	for id, want := range map[string]string{f.postID: library.AccessAll, f.canvasID: library.AccessOnlyYou, other: library.AccessCreator} {
		if got := items[id].Access; got == nil || got.Mode != want {
			t.Errorf("%s: %+v, want %s", id, got, want)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoteRowSaysWhenAgentsSeeOnlyTheTitle(t *testing.T) {
	f := newRowsFixture(t)
	id := f.canvas(t, "Listed", "words").ArtifactID
	for _, hidden := range []bool{false, true} {
		must(t, f.Permission.SetArtifactAccess(ctx, f.owner, id, permission.ArtifactAccessInput{Rule: permissiondomain.RuleFollow, Hidden: hidden}))
		data, err := json.Marshal(f.items(t)[id].Access)
		must(t, err)
		var got struct {
			TitleOnly *bool `json:"title_only"`
		}
		must(t, json.Unmarshal(data, &got))
		if got.TitleOnly == nil || *got.TitleOnly == hidden {
			t.Fatalf("hidden %t: title visibility missing or wrong in %s", hidden, data)
		}
	}
}

func TestHiddenNoteStillCountsExplicitAgentAccess(t *testing.T) {
	f := newRowsFixture(t)
	id := f.canvas(t, "Allowed", "words").ArtifactID
	must(t, f.Permission.SetArtifactAccess(ctx, f.owner, id, permission.ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents, Hidden: true}))
	if got := f.items(t)[id].Access.Mode; got != library.AccessAll {
		t.Fatalf("got %s, want all", got)
	}
}

// Unpublished, a row says that no agent reads it or sees its title, whatever
// was allowed; published again it says what it said.
func TestLibraryRowOfUnpublishedArtifact(t *testing.T) {
	f := newRowsFixture(t)
	before := f.items(t)[f.canvasID].Access
	must(t, f.Library.SetPublished(ctx, f.owner, f.canvasID, false))
	got := f.items(t)[f.canvasID].Access
	if before.Grants != 1 || got.Mode != library.AccessOnlyYou || got.Grants != 0 || got.FirstGrant != "" || got.TitleOnly == nil || *got.TitleOnly {
		t.Errorf("before %+v, unpublished %+v", before, got)
	}
	must(t, f.Library.SetPublished(ctx, f.owner, f.canvasID, true))
	if got := f.items(t)[f.canvasID].Access; !reflect.DeepEqual(got, before) {
		t.Errorf("published again %+v, want %+v", got, before)
	}
}

// Usual is what nobody chose: the level's answer, whatever the level is, and
// your own work that only you read. A choice that changes it, or a permission
// you gave, is not.
func TestLibraryRowSaysWhetherItsAccessIsTheUsual(t *testing.T) {
	f := newRowsFixture(t)
	set := func(id string, in permission.ArtifactAccessInput) {
		t.Helper()
		must(t, f.Permission.SetArtifactAccess(ctx, f.owner, id, in))
	}
	usual := func(when, id string, want bool) {
		t.Helper()
		a := f.items(t)[id].Access
		if a.Usual == nil || *a.Usual != want {
			t.Errorf("%s: %+v, want usual %t", when, a, want)
		}
	}
	own := f.canvas(t, "Mine", "words").ArtifactID
	usual("an agent's work at Same computer", f.postID, true)
	usual("a note with a permission", f.canvasID, false)
	usual("a note of your own", own, true)
	set(own, permission.ArtifactAccessInput{Rule: permissiondomain.RuleOwnerOnly, Hidden: true})
	usual("a note only you read", own, true)
	set(own, permission.ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents})
	usual("a note every agent reads", own, false)
	set(f.postID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleOwnerOnly})
	usual("an agent's work only you read", f.postID, false)

	other := f.post(t, "Other")
	f.setLevel(t, permissiondomain.LevelOwnWork)
	usual("an agent's work at Own work", other, true)
	set(other, permission.ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents})
	usual("one that every agent reads, at Own work", other, false)
}

// A row links only to files its owner has: a stored post can name one that
// never came with it, as its preview or as the image itself.
func TestLibraryRowLinksOnlyToFilesOfItsOwner(t *testing.T) {
	f := newRowsFixture(t)
	other := strings.Repeat("ab", 32)
	stored := func(id string, file media.FileRef) {
		t.Helper()
		th := &library.Thread{ID: id, Owner: f.owner, Author: permissiondomain.AuthorOwner, Kind: librarydomain.KindUpload, Title: id,
			Status: librarydomain.ThreadActive, NextSeq: 2, CreatedAt: f.Clock.Now(), UpdatedAt: f.Clock.Now()}
		must(t, f.Store.Library().CreateThread(ctx, th))
		must(t, f.Store.Library().CreatePost(ctx, &library.Post{ID: "p_" + id, Owner: f.owner, ThreadID: id, Seq: 1, Title: id, RetryID: id,
			CreatedAt: f.Clock.Now(), Attachments: []library.Attachment{{File: &file}}}))
	}
	preview := f.img
	preview.PreviewSHA256 = other
	stored("t_preview", preview)
	stored("t_image", media.FileRef{SHA256: other, Size: 1, Type: media.TypePNG, Name: "x.png"})
	items := f.items(t)
	if got := items["t_preview"].ThumbURL; !strings.Contains(got, f.img.SHA256) {
		t.Errorf("with a preview they don't have: %q, want the image %s", got, f.img.SHA256)
	}
	if got, ok := items["t_image"]; !ok || got.ThumbURL != "" {
		t.Errorf("with an image they don't have: %q, want the row without a picture", got.ThumbURL)
	}
}
