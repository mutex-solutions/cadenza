package library_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An upload is grouped under the phone or browser it came from, by the name
// it had then; one with no client stays under Yours.
func TestUploadsKeepTheirClient(t *testing.T) {
	f := setup(t)
	plain := f.upload(t, "Mockups", "m")
	ref := f.Upload("photo.webp", media.TypeWebP, []byte("photo"))
	f.Clock.Advance(time.Second)
	up, err := f.Library.Upload(ctx, f.owner, library.UploadArtifactInput{Title: "Whiteboard", Files: []media.FileRef{ref}, ClientID: "sd_pixel",
		ClientName: "Pixel 9"})
	if err != nil {
		t.Fatal(err)
	}
	p := f.page(t, library.Query{Who: librarydomain.WhoYours})
	if len(p.Items) != 2 || p.Items[0].ID != up.ArtifactID || p.Items[1].ID != plain.ArtifactID {
		t.Fatalf("both uploads, newest first: %+v", p.Items)
	}
	if it := p.Items[0]; it.ClientID != "sd_pixel" || it.ClientName != "Pixel 9" || it.Groups.Client != "c:Pixel 9" ||
		it.Groups.Author != librarydomain.GroupYours {
		t.Fatalf("the phone's upload: %+v", it)
	}
	if it := p.Items[1]; it.ClientID != "" || it.ClientName != "" || it.Groups.Client != librarydomain.GroupYours {
		t.Fatalf("an upload with no client: %+v", it)
	}
	want := []library.GroupCount{
		{Key: librarydomain.GroupYours, Total: 1, Matching: 1},
		{Key: "c:Pixel 9", Name: "Pixel 9", Total: 1, Matching: 1},
	}
	if got := p.Counts.Clients; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("client counts %+v, want %+v", got, want)
	}
}

// A draft belongs to the client it was started on, whichever client saves
// it later, and a new canvas takes its draft's client.
func TestDraftsKeepTheirClient(t *testing.T) {
	f := setup(t)
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Copy rules", Body: "One", ClientID: "sd_pixel", ClientName: "Pixel 9"})
	if err != nil {
		t.Fatal(err)
	}
	later := library.DraftInput{ID: d.ID, Title: "Copy rules", Body: "Two", ClientID: "sd_chrome", ClientName: "Chrome on macOS", Revision: &d.Revision}
	if _, err := f.Library.SaveDraft(ctx, f.owner, later); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "No client"}); err != nil {
		t.Fatal(err)
	}
	list, err := f.Library.Drafts(ctx, f.owner)
	if err != nil || len(list.Drafts) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	for _, s := range list.Drafts {
		wantID, wantName := "", ""
		if s.ID == d.ID {
			wantID, wantName = "sd_pixel", "Pixel 9"
		}
		if s.ClientID != wantID || s.ClientName != wantName {
			t.Fatalf("draft %q: client %q %q, want %q %q", s.Title, s.ClientID, s.ClientName, wantID, wantName)
		}
	}
	out, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision + 1})
	if err != nil {
		t.Fatal(err)
	}
	p := f.page(t, library.Query{Who: librarydomain.WhoYours})
	if len(p.Items) != 1 || p.Items[0].ID != out.ArtifactID || p.Items[0].ClientName != "Pixel 9" || p.Items[0].Groups.Client != "c:Pixel 9" {
		t.Fatalf("the canvas is the phone's: %+v", p.Items)
	}
}
