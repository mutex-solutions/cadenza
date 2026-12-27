package fileshare_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A post with pages goes through a .cadenza file whole: every page, the
// folded part, the picture a block shows; and the page inside the file,
// read without Cadenza, names each page.
func TestPagesRoundTripThroughAFile(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	file, shot := exportedPages(t, alex)
	readablePageNamesPages(t, entry(t, file, "index.html"))
	out, err := mai.open(t, file, true)
	if err != nil {
		t.Fatal(err)
	}
	tv, err := mai.Library.ThreadView(ctx, mai.owner, out.ArtifactID)
	if err != nil {
		t.Fatal(err)
	}
	if tv.Posts[0].Lang != "vi" {
		t.Fatal("opened file lost language")
	}
	att := tv.Posts[0].Attachments
	if len(att) != 1 || att[0].Template != template.LayoutName {
		t.Fatalf("opened: %+v", att)
	}
	var v template.View
	if err := json.Unmarshal(att[0].Data, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Pages) != 2 || v.Pages[1].Title != "Screens" || len(v.Slots) != 3 || !v.Slots[2].Folded || v.Slots[2].Heading != "Risks" {
		t.Fatalf("the opened artifact lost its pages: %s", att[0].Data)
	}
	if files := template.ViewFiles(att[0].Data); len(files) != 1 || files[0].SHA256 != shot.SHA256 {
		t.Fatalf("the opened artifact lost its picture: %+v", files)
	}
	if _, ok := mai.Blobs.Get(shot.SHA256); !ok {
		t.Fatal("the picture's bytes did not arrive")
	}
}

func readablePageNamesPages(t *testing.T, page string) {
	t.Helper()
	for _, want := range []string{"# Overview", "Promo field below total.", "# Screens", "Risks", "Hidden until opened.", "after.webp"} {
		if !strings.Contains(page, want) {
			t.Errorf("the readable page lacks %q: %s", want, page)
		}
	}
}

// exportedPages posts two pages with a picture on alex's side and exports
// the artifact; it returns the file's bytes and the picture.
func exportedPages(t *testing.T, alex *side) ([]byte, media.FileRef) {
	t.Helper()
	a := alex.agent(t)
	shot := alex.UploadAs(t, a, "after.webp", media.TypeWebP, []byte("after-bytes"))
	data, _ := json.Marshal(map[string]any{"$pages": []any{
		map[string]any{"id": "start", "title": "Overview", "blocks": []any{
			map[string]any{"name": "intro", "block": "text", "value": "Promo field below total."}}},
		map[string]any{"id": "shots", "title": "Screens", "blocks": []any{
			map[string]any{"name": "after", "block": "image", "label": "After", "value": map[string]any{"file": shot}},
			map[string]any{"name": "risks", "block": "text", "label": "Risks", "folded": true, "value": "Hidden until opened."}}}}})
	show, err := alex.Library.Show(ctx, a, library.ShowInput{Title: "Checkout", Lang: "vi", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: template.LayoutName, Data: data}}})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := alex.share.Export(ctx, alex.owner, show.ThreadID, fileshare.ExportFileInput{SenderName: "Alex Le"})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := alex.Blobs.Get(ex.File.SHA256)
	return file, shot
}
