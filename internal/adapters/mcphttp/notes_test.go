package mcphttp_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A cloud agent opens a canvas that saves itself over /mcp: it gets what is
// written as a version, also the letters no version held yet.
func TestOpenACanvasThatSavesItselfOverMCP(t *testing.T) {
	e, srv, key := setup(t)
	ctx := context.Background()
	owner, _ := e.Owner(t)
	if _, err := e.Permission.SetLevel(ctx, owner, spec.LevelEverything); err != nil {
		t.Fatal(err)
	}
	rev := int64(0)
	d, err := e.Library.SaveDraft(ctx, owner, library.DraftInput{Title: "Trip", Body: "Pack the", Revision: &rev, Live: true})
	if err != nil {
		t.Fatal(err)
	}
	kept, err := e.Library.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision, Keep: true})
	if err != nil {
		t.Fatal(err)
	}
	in := library.DraftInput{ID: d.ID, Title: "Trip", Body: "Pack the tent", Revision: &d.Revision, Live: true}
	if _, err := e.Library.SaveDraft(ctx, owner, in); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, key)
	out, isErr := call(t, cs, "open", map[string]any{"artifact": kept.ArtifactID})
	if isErr || !strings.Contains(out, "Pack the tent") || !strings.Contains(out, `"version":2`) {
		t.Fatalf("open: %s", out)
	}
}
