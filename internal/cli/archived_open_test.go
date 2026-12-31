package cli

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// open tells a person and an agent alike that an archived artifact can't be
// edited, and why; one from a server that doesn't say reads as before.
func TestOpenSaysThatAnArtifactIsArchived(t *testing.T) {
	id := kernel.NewID("t")
	f := newFakeAPI(t)
	read := spec.ArtifactContent{Artifact: spec.ArtifactEntry{ID: id, Title: "Plan"}, Version: 1, Archived: true,
		Posts: []spec.PostView{{ID: "p_1", Seq: 1, Title: "Plan", Summary: "The plan"}}}
	f.answer("GET /api/v1/artifacts/"+id, read)
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	r := f.runText("open", id)
	if out := r.out.String(); r.code != 0 || !strings.Contains(out, "Can edit:  no") || !strings.Contains(out, "Next: It is archived") {
		t.Errorf("exit %d: %s%s", r.code, out, r.errOut.String())
	}
	read.Archived, read.CanEdit = false, true
	f.answer("GET /api/v1/artifacts/"+id, read)
	if out := f.runText("open", id).out.String(); !strings.Contains(out, "Can edit:  yes") || strings.Contains(out, "archived") {
		t.Errorf("not archived: %s", out)
	}
}
