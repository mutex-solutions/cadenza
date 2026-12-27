package e2e

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An old note keeps its filled block when the person edits the note again:
// the note is published, its draft is gone, and the editor starts a new
// draft of the note with the files the note has. That works after a new
// version of the block is in use, after the block is removed, and after
// it is brought back.
func TestThirdOldNoteIsEditedAfterItsBlockMovedOn(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		var f media.FileRef
		s.api("POST", "/api/v1/blocks/weekly-numbers/fill", spec.BlockFillInput{Data: []byte(`{"title":"One"}`)}, &f)
		var draft spec.DraftOutput
		s.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Notes", Body: "![Numbers](" + f.Name + ")", Files: []media.FileRef{f}}, &draft)
		var note spec.PublishOutput
		s.api("POST", "/api/v1/drafts/"+draft.ID+"/publish", nil, &note)
		path := "/api/v1/catalog/block/weekly-numbers"
		version := note.Version
		for i, step := range []struct {
			what string
			do   func()
		}{
			{"nothing changed", func() {}},
			{"a new version is in use", func() {
				s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: strings.ReplaceAll(weeklyBlock, "<b>", "<strong>")}, nil)
			}},
			{"the block is removed", func() { s.api("DELETE", path, nil, nil) }},
			{"the block is brought back", func() { s.api("POST", path+"/restore", nil, nil) }},
		} {
			step.do()
			for _, live := range []bool{false, true} {
				body := strings.Repeat("One more line\n\n", 2*i+1) + "![Numbers](" + f.Name + ")"
				if live {
					body = "Typed in the editor that saves by itself\n\n" + body
				}
				code, o := s.do(s.owner, "POST", "/api/v1/drafts", spec.DraftInput{ArtifactID: note.ArtifactID, Title: "Notes", Body: body, Files: []media.FileRef{f}, Live: live, BaseVersion: version})
				if code >= 300 {
					t.Errorf("after %s the person cannot edit the old note that holds the block as it was filled (live: %v): %d %v %v", step.what, live, code, o["error"], o["message"])
					continue
				}
				code, o = s.do(s.owner, "POST", "/api/v1/drafts/"+str(o, "id")+"/publish", nil)
				if code >= 300 {
					t.Errorf("after %s the edit of the old note is not published (live: %v): %d %v %v", step.what, live, code, o["error"], o["message"])
					continue
				}
				version = int(o["version"].(float64))
			}
		}
	})
}
