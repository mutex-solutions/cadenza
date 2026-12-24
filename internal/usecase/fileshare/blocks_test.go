package fileshare_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// agent is a session of an agent on s's machine.
func (s *side) agent(t *testing.T) library.Actor {
	t.Helper()
	_, a := s.Session(t, s.Machine(t, "vm-03"), "session-1")
	return a
}

func entry(t *testing.T, file []byte, name string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	rc, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return string(b)
}

// An agent's artifact exports with its filled template and the pictures it
// shows, and opens elsewhere as the same artifact: the template in its
// place with its pictures stored, the attached file after it.
func TestAgentArtifactRoundTrips(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	a := alex.agent(t)
	before := alex.UploadAs(t, a, "before.webp", media.TypeWebP, []byte("before-bytes"))
	after := alex.UploadAs(t, a, "after.webp", media.TypeWebP, []byte("after-bytes"))
	notes := alex.UploadAs(t, a, "notes.pdf", media.TypePDF, []byte("%PDF-notes"))
	data, _ := json.Marshal(map[string]any{
		"summary": "Promo field below total.",
		"before":  map[string]any{"file": before},
		"after":   map[string]any{"file": after},
		"changes": []string{"Promo field moved"},
	})
	show, err := alex.Library.Show(ctx, a, library.ShowInput{Title: "Checkout redesign", Summary: "Done", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "ui-change", Data: data}, {File: &notes}}})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := alex.share.Export(ctx, alex.owner, show.ThreadID, fileshare.ExportFileInput{SenderName: "Alex Le"})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := alex.Blobs.Get(ex.File.SHA256)
	if page := entry(t, file, "index.html"); !strings.Contains(page, "Promo field below total.") || !strings.Contains(page, "before.webp") {
		t.Errorf("the readable page lacks the template's words or pictures: %s", page)
	}

	first, err := mai.open(t, file, false)
	if err != nil || first.Files != 3 {
		t.Fatalf("a first look counts the pictures and the file: %+v %v", first, err)
	}
	out, err := mai.open(t, file, true)
	if err != nil {
		t.Fatal(err)
	}
	wantOpenedWhole(t, mai, out.ArtifactID, before, after, notes)

	// Opened, it exports again whole.
	again, err := mai.share.Export(ctx, mai.owner, out.ArtifactID, fileshare.ExportFileInput{})
	if err != nil {
		t.Fatal(err)
	}
	refile, _ := mai.Blobs.Get(again.File.SHA256)
	if back, err := alex.open(t, refile, true); err != nil || back.Files != 3 {
		t.Fatalf("exporting an opened artifact: %+v %v", back, err)
	}
}

// The opened artifact has the template in its place with its pictures
// stored, and the attached file after it.
func wantOpenedWhole(t *testing.T, mai *side, id string, before, after, notes media.FileRef) {
	t.Helper()
	v, err := mai.Library.ThreadView(ctx, mai.owner, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Posts) != 1 || len(v.Posts[0].Attachments) != 2 {
		t.Fatalf("opened: %+v", v.Posts)
	}
	block, attached := v.Posts[0].Attachments[0], v.Posts[0].Attachments[1]
	if block.Template != "ui-change" || block.File != nil || attached.File == nil || attached.File.Name != "notes.pdf" {
		t.Fatalf("attachments out of place: %+v %+v", block, attached)
	}
	for _, want := range []string{"Promo field below total.", before.SHA256, after.SHA256} {
		if !strings.Contains(string(block.Data), want) {
			t.Errorf("the opened template lacks %q: %s", want, block.Data)
		}
	}
	for _, f := range []media.FileRef{before, after, notes} {
		if b, ok := mai.Blobs.Get(f.SHA256); !ok || int64(len(b)) != f.Size {
			t.Errorf("%s was not stored on opening", f.Name)
		}
		if err := mai.Files.Confirm(ctx, mai.owner, []media.FileRef{f}); err != nil {
			t.Errorf("%s is not the opener's file: %v", f.Name, err)
		}
	}
}

// The export holds the version asked for, and the latest when none is.
func TestExportNamedVersion(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	a := alex.agent(t)
	note := func(text string) []library.AttachmentInput {
		data, _ := json.Marshal(map[string]any{"summary": text})
		return []library.AttachmentInput{{Template: "progress", Data: data}}
	}
	one, err := alex.Library.Show(ctx, a, library.ShowInput{Title: "Report", RetryID: "r1", Attachments: note("first words")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := alex.Library.Show(ctx, a, library.ShowInput{Title: "Report", ThreadID: one.ThreadID, RetryID: "r2", Attachments: note("second words")}); err != nil {
		t.Fatal(err)
	}
	for version, want := range map[int]string{1: "first words", 2: "second words", 0: "second words"} {
		ex, err := alex.share.Export(ctx, alex.owner, one.ThreadID, fileshare.ExportFileInput{Version: version})
		if err != nil {
			t.Fatal(err)
		}
		if version != 0 && ex.Version != version || version == 0 && ex.Version != 2 {
			t.Errorf("asked for version %d, the file holds %d", version, ex.Version)
		}
		file, _ := alex.Blobs.Get(ex.File.SHA256)
		out, err := mai.open(t, file, true)
		if err != nil {
			t.Fatal(err)
		}
		v, err := mai.Library.ThreadView(ctx, mai.owner, out.ArtifactID)
		if err != nil {
			t.Fatal(err)
		}
		if out.Version != ex.Version || !strings.Contains(string(v.Posts[0].Attachments[0].Data), want) {
			t.Errorf("version %d opened as %d with %s", version, out.Version, v.Posts[0].Attachments[0].Data)
		}
	}
	if _, err := alex.share.Export(ctx, alex.owner, one.ThreadID, fileshare.ExportFileInput{Version: 9}); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("a version that does not exist: %v", err)
	}
}

// Charts hold data, never files: a row that looks like a stored file neither
// stops the export nor counts as one of its files.
func TestExportReadsNoFilesFromCharts(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	a := alex.agent(t)
	for _, sha := range []string{"abc123", strings.Repeat("c", 64)} {
		data := json.RawMessage(`{"headline":[{"label":"files","value":1}],"findings":["ok"],"chart":{"mark":"bar",` +
			`"data":{"values":[{"name":"a","size":1,"file":{"sha256":"` + sha + `"}}]}}}`)
		show, err := alex.Library.Show(ctx, a, library.ShowInput{Title: "Sizes", RetryID: sha,
			Attachments: []library.AttachmentInput{{Template: "data-report", Data: data}}})
		if err != nil {
			t.Fatal(err)
		}
		ex, err := alex.share.Export(ctx, alex.owner, show.ThreadID, fileshare.ExportFileInput{SenderName: "Alex Le"})
		if err != nil {
			t.Fatalf("%s: %v", sha, err)
		}
		file, _ := alex.Blobs.Get(ex.File.SHA256)
		if out, err := mai.open(t, file, true); err != nil || out.Files != 0 {
			t.Fatalf("%s opened: %+v %v", sha, out, err)
		}
	}
}

// A picture only a filled template shows is a file of the opened artifact
// like any other: an agent that can read the artifact can read it, and it
// stays when another artifact using it is deleted.
func TestOpenedTemplatePicturesStayInUse(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	a := alex.agent(t)
	pixels := []byte("after-bytes")
	after := alex.UploadAs(t, a, "after.webp", media.TypeWebP, pixels)
	data, _ := json.Marshal(map[string]any{"summary": "x", "after": map[string]any{"file": after}, "changes": []string{"y"}})
	show, err := alex.Library.Show(ctx, a, library.ShowInput{Title: "Redesign", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "ui-change", Data: data}}})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := alex.share.Export(ctx, alex.owner, show.ThreadID, fileshare.ExportFileInput{SenderName: "Alex Le"})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := alex.Blobs.Get(ex.File.SHA256)
	own, err := mai.Library.Upload(ctx, mai.owner, library.UploadArtifactInput{Title: "Same picture",
		Files: []media.FileRef{mai.Upload("after.webp", media.TypeWebP, pixels)}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := mai.open(t, file, true)
	if err != nil {
		t.Fatal(err)
	}
	reader := mai.agent(t)
	if err := mai.Library.Delete(ctx, mai.owner, own.ArtifactID); err != nil {
		t.Fatal(err)
	}
	if _, err := mai.Library.AgentFileURL(ctx, reader, after.SHA256, ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("before the agent may read the artifact: %v", err)
	}
	if err := mai.Permission.SetArtifactAccess(ctx, mai.owner, out.ArtifactID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents}); err != nil {
		t.Fatal(err)
	}
	if _, err := mai.Library.AgentFileURL(ctx, reader, after.SHA256, ""); err != nil {
		t.Fatalf("the picture of a readable artifact: %v", err)
	}
	mai.Clock.Advance(library.DeleteGrace + time.Hour)
	if res, err := mai.Library.Sweep(ctx); err != nil || res.Purged != 1 {
		t.Fatalf("sweep: %+v %v", res, err)
	}
	if _, ok := mai.Blobs.Get(after.SHA256); !ok {
		t.Fatal("the opened artifact's picture was deleted as unused")
	}
}

// An artifact made with the sender's own template can be shared by whoever
// opened it, pictures included: its view came with the file.
func TestOpenedCustomTemplateCanBeShared(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	a := alex.agent(t)
	def := json.RawMessage(`{"name":"weekly-card","use_for":"r","guide":"g","slots":[{"name":"body","block":"text","required":true},` +
		`{"name":"shot","block":"image"}],"example":{"body":"Hello"}}`)
	if _, err := alex.Catalog.Make(ctx, alex.owner, catalogdomain.SourceAgent, def); err != nil {
		t.Fatal(err)
	}
	shot := alex.UploadAs(t, a, "shot.webp", media.TypeWebP, []byte("shot-bytes"))
	data, _ := json.Marshal(map[string]any{"body": "Hello", "shot": map[string]any{"file": shot}})
	show, err := alex.Library.Show(ctx, a, library.ShowInput{Title: "Weekly", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "weekly-card", Data: data}}})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := alex.share.Export(ctx, alex.owner, show.ThreadID, fileshare.ExportFileInput{SenderName: "Alex Le"})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := alex.Blobs.Get(ex.File.SHA256)
	out, err := mai.open(t, file, true)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := mai.Library.Snapshot(ctx, mai.owner, out.ArtifactID, 0)
	if err != nil {
		t.Fatalf("sharing it: %v", err)
	}
	if len(snap.Files) != 1 || snap.Files[0].SHA256 != shot.SHA256 {
		t.Fatalf("files to copy along: %+v", snap.Files)
	}
}

// weekly is an artifact mai opened from a file, filled from a template only
// alex's server has, with the picture shot after an attached file.
func weekly(t *testing.T, mai *side) (id string, notes, shot media.FileRef) {
	t.Helper()
	alex := newSide(t, 1)
	a := alex.agent(t)
	def := json.RawMessage(`{"name":"weekly-card","use_for":"r","guide":"g","slots":[{"name":"body","block":"text","required":true},` +
		`{"name":"shot","block":"image"}],"example":{"body":"Hello"}}`)
	if _, err := alex.Catalog.Make(ctx, alex.owner, catalogdomain.SourceAgent, def); err != nil {
		t.Fatal(err)
	}
	notes = alex.UploadAs(t, a, "notes.pdf", media.TypePDF, []byte("%PDF-notes"))
	shot = alex.UploadAs(t, a, "shot.webp", media.TypeWebP, []byte("shot-bytes"))
	data, _ := json.Marshal(map[string]any{"body": "Hello **there**", "shot": map[string]any{"file": shot}})
	show, err := alex.Library.Show(ctx, a, library.ShowInput{Title: "Weekly", RetryID: "r1",
		Attachments: []library.AttachmentInput{{File: &notes}, {Template: "weekly-card", Data: data}}})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := alex.share.Export(ctx, alex.owner, show.ThreadID, fileshare.ExportFileInput{SenderName: "Alex Le"})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := alex.Blobs.Get(ex.File.SHA256)
	out, err := mai.open(t, file, true)
	if err != nil {
		t.Fatal(err)
	}
	return out.ArtifactID, notes, shot
}

// moved exports mai's account into a new server.
func moved(t *testing.T, mai *side) *side {
	t.Helper()
	var z bytes.Buffer
	if err := mai.Accounts.Export(ctx, mai.owner, &z); err != nil {
		t.Fatal(err)
	}
	to := newSide(t, 3)
	if _, err := to.Accounts.Import(ctx, to.owner, "", bytes.NewReader(z.Bytes()), int64(z.Len())); err != nil {
		t.Fatal(err)
	}
	return to
}

// A filled template this server doesn't have moves with the account as it was
// shown, and exports to a file that opens, also when the file before it was
// lost on the way.
func TestUnknownTemplateMovesWithTheAccount(t *testing.T) {
	for _, lost := range []bool{false, true} {
		mai := newSide(t, 2)
		id, notes, shot := weekly(t, mai)
		if lost {
			if err := mai.Blobs.Delete(ctx, notes.SHA256); err != nil {
				t.Fatal(err)
			}
		}
		to := moved(t, mai)
		ex, err := to.share.Export(ctx, to.owner, id, fileshare.ExportFileInput{SenderName: "Mai"})
		if err != nil {
			t.Fatalf("exporting it again (file lost %v): %v", lost, err)
		}
		file, _ := to.Blobs.Get(ex.File.SHA256)
		next := newSide(t, 4)
		out, err := next.open(t, file, true)
		if err != nil {
			t.Fatalf("the exported file can't be opened (file lost %v): %v", lost, err)
		}
		snap, err := next.Library.Snapshot(ctx, next.owner, out.ArtifactID, 0)
		if err != nil {
			t.Fatal(err)
		}
		atts := snap.Post.Attachments
		if view := string(atts[len(atts)-1].Data); !strings.Contains(view, "Hello **there**") || !strings.Contains(view, shot.SHA256) {
			t.Fatalf("the template lost what it showed (file lost %v): %s", lost, view)
		}
	}
}

// A filled template that can't be read is refused at once: the file would be
// one nobody can open.
func TestExportRefusesATemplateNobodyCouldOpen(t *testing.T) {
	alex := newSide(t, 1)
	page := alex.Upload("plan.html", media.TypeHTML, []byte("<p>launch</p>"))
	up, err := alex.Library.Upload(ctx, alex.owner, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{page}})
	if err != nil {
		t.Fatal(err)
	}
	out := up.ArtifactID
	if err := alex.Store.Library().CreatePost(ctx, &library.Post{ID: "p_blank", Owner: alex.owner, ThreadID: out, Seq: 9, RetryID: "blank",
		CreatedAt: alex.Clock.Now(), Attachments: []library.Attachment{{Template: "weekly-card", Version: 1, Data: json.RawMessage(`{"body":"x"}`)}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := alex.share.Export(ctx, alex.owner, out, fileshare.ExportFileInput{SenderName: "Alex Le"}); !kernel.Is(err, kernel.KindInvalid) ||
		!strings.Contains(err.Error(), "weekly-card") {
		t.Fatalf("an artifact that can't be opened again was exported: %v", err)
	}
}

// Opening the original file again still works when the copy opened from it has
// lost what its template showed: it is how to get that back.
func TestOpenAgainAfterATemplateWentBlank(t *testing.T) {
	mai, alex := newSide(t, 2), newSide(t, 1)
	file := alex.exportPage(t, "Alex Le")
	first, err := mai.open(t, file, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := mai.Store.Library().CreatePost(ctx, &library.Post{ID: "p_blank", Owner: mai.owner, ThreadID: first.ArtifactID, Seq: 9, RetryID: "blank",
		CreatedAt: mai.Clock.Now(), Attachments: []library.Attachment{{Template: "weekly-card", Version: 1, Data: json.RawMessage(`{"body":"x"}`)}}}); err != nil {
		t.Fatal(err)
	}
	ref := mai.Upload("in.cadenza", media.TypeOctetStream, file)
	again, err := mai.share.Open(ctx, mai.owner, fileshare.OpenFileInput{File: ref, Accept: true, Check: true})
	if err != nil || again.Status != fileshare.OpenFileHaveIt {
		t.Fatalf("looking at the file again: %+v %v", again, err)
	}
	if _, err := mai.share.Open(ctx, mai.owner, fileshare.OpenFileInput{File: ref, Accept: true}); err != nil {
		t.Fatalf("adding it anyway: %v", err)
	}
}
