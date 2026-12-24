package fileshare_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestCanvasExportTitleAfterRename(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	var id string
	for _, title := range []string{"First", "Second"} {
		d, err := alex.Library.SaveDraft(ctx, alex.owner, library.DraftInput{ArtifactID: id, Title: title, Body: title})
		if err != nil {
			t.Fatal(err)
		}
		pub, err := alex.Library.PublishDraft(ctx, alex.owner, library.PublishDraftInput{ID: d.ID})
		if err != nil {
			t.Fatal(err)
		}
		id = pub.ArtifactID
	}
	if err := alex.Library.Rename(ctx, alex.owner, id, "Final"); err != nil {
		t.Fatal(err)
	}
	for version, title := range map[int]string{1: "First", 2: "Final", 0: "Final"} {
		ex, err := alex.share.Export(ctx, alex.owner, id, fileshare.ExportFileInput{Version: version})
		if err != nil {
			t.Fatal(err)
		}
		file, _ := alex.Blobs.Get(ex.File.SHA256)
		out, err := mai.open(t, file, true)
		if err != nil {
			t.Fatal(err)
		}
		if out.Title != title || ex.File.Name != strings.ToLower(title)+".cadenza" {
			t.Errorf("version %d: opened %q from %q, want title %q", version, out.Title, ex.File.Name, title)
		}
	}
}

// A canvas within the canvas body limit but over the post summary limit
// exports and reopens unchanged.
func TestCanvasOverSummaryLimitRoundTrips(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	body := strings.Repeat("a", 5000)
	d, err := alex.Library.SaveDraft(ctx, alex.owner, library.DraftInput{Title: "Long canvas", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	pub, err := alex.Library.PublishDraft(ctx, alex.owner, library.PublishDraftInput{ID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := alex.share.Export(ctx, alex.owner, pub.ArtifactID, fileshare.ExportFileInput{})
	if err != nil {
		t.Fatal(err)
	}
	file, ok := alex.Blobs.Get(ex.File.SHA256)
	if !ok {
		t.Fatal("the exported file is not stored")
	}
	out, err := mai.open(t, file, true)
	if err != nil {
		t.Fatalf("opening a 5000-character canvas: %v", err)
	}
	v, err := mai.Library.ThreadView(ctx, mai.owner, out.ArtifactID)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Posts) != 1 || v.Posts[0].Summary != body {
		t.Fatalf("the canvas body did not round-trip: %d posts, %d characters", len(v.Posts), len(v.Posts[0].Summary))
	}
}
