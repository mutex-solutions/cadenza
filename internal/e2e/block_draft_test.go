package e2e

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestDraftRestoresOnlyItsOwnBlock(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		var f media.FileRef
		s.api("POST", "/api/v1/blocks/weekly-numbers/fill", spec.BlockFillInput{Data: []byte(`{"title":"One"}`)}, &f)
		in := spec.DraftInput{Title: "Week", Body: "One", Files: []media.FileRef{f}}
		var draft spec.DraftOutput
		s.api("POST", "/api/v1/drafts", in, &draft)
		var note spec.PublishOutput
		s.api("POST", "/api/v1/drafts/"+draft.ID+"/publish", nil, &note)
		s.api("DELETE", "/api/v1/catalog/block/weekly-numbers", nil, nil)
		if code, _ := s.do(s.owner, "POST", "/api/v1/drafts", in); code < 400 {
			t.Error("added a removed block to a different note")
		}
		in.Live = true
		in.ArtifactID = note.ArtifactID
		in.BaseVersion = note.Version
		in.Files = nil
		s.api("POST", "/api/v1/drafts", in, &draft)
		in.ID = draft.ID
		in.Revision = &draft.Revision
		in.ArtifactID = ""
		changed := *f.Block
		changed.Data = []byte(`{"title":"Two"}`)
		in.Files = []media.FileRef{f}
		in.Files[0].Block = &changed
		if code, _ := s.do(s.owner, "POST", "/api/v1/drafts", in); code < 400 {
			t.Error("changed fields count as the original block")
		}
		// Undo the removal before this edit becomes a version.
		in.Files[0] = f
		s.api("POST", "/api/v1/drafts", in, &draft)
		var kept spec.PublishOutput
		s.api("POST", fmt.Sprintf("/api/v1/drafts/%s/publish?revision=%d&keep=true", draft.ID, draft.Revision), nil, &kept)
		// Older editors save without a revision before publishing.
		in.Revision = nil
		in.Live = false
		in.BaseVersion = kept.Version
		var older spec.DraftOutput
		s.api("POST", "/api/v1/drafts", in, &older)
		if older.OtherDraft != "" {
			t.Error("unchanged block made a second draft")
		}
		if kept.Version != note.Version {
			t.Errorf("undo made version %d of an unchanged note", kept.Version)
		}
	})
}
