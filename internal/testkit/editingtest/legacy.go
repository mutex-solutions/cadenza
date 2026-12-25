package editingtest

// Clients before joint editing did not name the version they worked from.

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func oldCLI(t *testing.T, d *desk) {
	first := d.share(t)
	id := first.ThreadID
	var second, third spec.ShowOutput
	d.maker.call(t, "POST", "posts", note(id, "own work", 0), &second)
	wantConflict(t, d.editor.send(t, "POST", "posts", note(id, "old editor", 0)), id)
	d.editor.call(t, "POST", "posts", note(id, "joint work", 2), &third)
	wantConflict(t, d.maker.send(t, "POST", "posts", note(id, "old maker", 0)), id)
	var view spec.ThreadView
	d.owner.call(t, "GET", "threads/"+id, nil, &view)
	if len(view.Posts) != 3 || view.Posts[1].ID != second.PostID || view.Posts[2].ID != third.PostID {
		t.Fatalf("old CLI changed shared history: %+v", view.Posts)
	}
}
