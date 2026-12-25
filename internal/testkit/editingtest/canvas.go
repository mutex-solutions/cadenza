package editingtest

// A second version can arrive between the owner's autosave and Publish.

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func canvasAutosave(t *testing.T, d *desk) {
	var draft spec.DraftOutput
	d.owner.call(t, "POST", "drafts", fields{"title": "Plan", "body": "first", "revision": 0}, &draft)
	var canvas spec.PublishOutput
	d.owner.call(t, "POST", fmt.Sprintf("drafts/%s/publish?revision=%d", draft.ID, draft.Revision), nil, &canvas)
	id := canvas.ArtifactID
	d.allow(t, id)
	const body = "My draft\n\nTiếng Việt 🎻\n"
	var saved spec.DraftOutput
	d.owner.call(t, "POST", "drafts", fields{"artifact_id": id, "title": "Notes", "body": body, "revision": 0, "base_version": 1}, &saved)
	d.editor.call(t, "POST", "posts", note(id, "editor text", 1), nil)
	path := fmt.Sprintf("drafts/%s/publish?revision=%d&base_version=1", saved.ID, saved.Revision)
	wantConflict(t, d.owner.send(t, "POST", path, nil), id)
	var kept spec.Draft
	d.owner.call(t, "GET", "drafts/"+saved.ID, nil, &kept)
	if kept.Body != body || kept.Title != "Notes" || kept.BaseVersion != 1 || kept.Revision != saved.Revision || kept.ArtifactID != id {
		t.Errorf("draft after conflict: %+v, want original text at revision %d", kept, saved.Revision)
	}
	var view spec.ThreadView
	d.owner.call(t, "GET", "threads/"+id, nil, &view)
	if len(view.Posts) != 2 || view.Posts[0].Summary != "first" || view.Posts[1].Summary != "editor text" {
		t.Fatalf("published canvas after conflict: %+v", view.Posts)
	}
}
