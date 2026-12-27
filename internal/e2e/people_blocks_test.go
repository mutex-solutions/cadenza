package e2e

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const photoCard = `{"name":"photo-card","fields":[{"name":"shot","type":"picture"}],"html":"<img data-cz-file='{{shot}}'>","sample":{}}`

// photoNote is a note of Long's with a filled block that holds a picture,
// which Mai may edit. It answers the block's file and its picture.
func (w *town) photoNote() (id string, block, shot media.FileRef) {
	w.t.Helper()
	long := w.long
	long.newNotesFollowLevel()
	long.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: photoCard}, nil)
	shot = long.uploadTyped(long.owner, "shot.png", media.TypePNG, screenshot(w.t, 30, 30))
	long.api("POST", "/api/v1/blocks/photo-card/fill", spec.BlockFillInput{Data: rawJSON(obj{"shot": obj{"file": shot}})}, &block)
	if block.Block == nil || len(block.Block.Pictures) != 1 {
		w.t.Fatalf("the block has no picture: %+v", block)
	}
	var draft spec.DraftOutput
	long.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Trip", Body: "![Photo](" + block.Name + ")", Files: []media.FileRef{block}}, &draft)
	var made spec.PublishOutput
	long.api("POST", "/api/v1/drafts/"+draft.ID+"/publish", nil, &made)
	long.lets(w.mai, made.ArtifactID, "edit")
	return made.ArtifactID, block, shot
}

// A block's pictures are part of the note as its other files are: who may
// edit the note saves its words, also through their agent, and the block
// stays what its owner made it.
func TestWhoMayEditSavesANoteWithABlockOfPictures(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		id, block, shot := w.photoNote()
		note := "/api/v1/artifacts/" + id + "/note"
		var text spec.NoteText
		w.mai.api("GET", note, nil, &text)
		w.mai.ok("POST", note, obj{"base_version": 1, "body": text.Body + "\n\nMai", "files": text.Files})
		w.mai.opensAllowed(id)
		w.mai.mustCadenza("note-save", id, "2", text.Body+"\n\nMai's agent")
		// Without the block, and with it again, as Undo does.
		w.mai.ok("POST", note, obj{"base_version": 3, "body": "Mai"})
		w.mai.ok("POST", note, obj{"base_version": 4, "body": text.Body, "files": text.Files})
		w.long.api("GET", note, nil, &text)
		if text.Version != 5 || len(text.Files) != 1 || jsonText(text.Files[0]) != jsonText(block) {
			t.Errorf("Long reads version %d with %s, want %s", text.Version, jsonText(text.Files), jsonText(block))
		}
		w.mai.ok("GET", "/api/v1/artifacts/"+id+"/files/"+shot.SHA256, nil)
	})
}

// Naming a file by its hash opens it to nobody: not as a picture of the
// note's block, not in the block's fields, and not as a file of its own.
func TestABlockInASharedNoteOpensNoOtherFile(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		id, block, shot := w.photoNote()
		long, mai := w.long, w.mai
		note := "/api/v1/artifacts/" + id + "/note"
		secret := long.uploadTyped(long.owner, "secret.png", media.TypePNG, screenshot(t, 41, 41))
		long.api("POST", "/api/v1/artifacts/uploads", obj{"title": "Secret", "files": []media.FileRef{secret}}, nil)
		own := mai.uploadTyped(mai.owner, "own.png", media.TypePNG, screenshot(t, 21, 21))
		page := mai.uploadTyped(mai.owner, "own.html", media.TypeHTML, []byte("<p>own"))
		lie := func(f media.FileRef, name string) media.FileRef {
			f.Name = name
			f.Block = &media.BlockUse{Name: "photo-card", Version: 1, Data: rawJSON(obj{"shot": obj{"file": secret}}), Pictures: []media.DrawingImage{secret.DrawingImage()}}
			return f
		}
		preview := own
		preview.PreviewSHA256 = secret.SHA256
		// The block's own picture, as a file beside it, is no upload of hers either.
		for name, files := range map[string][]media.FileRef{
			"the file itself":              {block, secret},
			"a preview":                    {block, preview},
			"a page of hers as a block":    {block, lie(page, "own.html")},
			"a picture of hers as a block": {block, lie(own, "own.png")},
			"the picture of the block":     {block, shot},
			"a preview of the block's": {block, func() media.FileRef {
				f := own
				f.PreviewSHA256 = shot.SHA256
				return f
			}()},
		} {
			if code, out := mai.do(mai.owner, "POST", note, obj{"base_version": 1, "body": name, "files": files}); code != http.StatusBadRequest {
				t.Errorf("%s: %d %v", name, code, out)
			}
		}
		// A block the note has stays as stored, whatever the save says is in it.
		for i, name := range []string{block.Name, "renamed.html"} {
			mai.ok("POST", note, obj{"base_version": i + 1, "body": name, "files": []media.FileRef{lie(block, name)}})
		}
		stored, _ := json.Marshal(long.opens(id))
		if strings.Contains(string(stored), secret.SHA256) || !strings.Contains(string(stored), shot.SHA256) {
			t.Errorf("the note now holds %s", stored)
		}
		for _, path := range []string{"/api/v1/artifacts/" + id + "/files/", "/api/v1/files/"} {
			mai.gets("Long's other file", http.StatusNotFound, "", "GET", path+secret.SHA256, nil)
		}
	})
}
