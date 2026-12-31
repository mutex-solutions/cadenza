package mcptools

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// archivedOpener is a server whose artifact the owner archived.
type archivedOpener struct{ fakeOpener }

func (o *archivedOpener) Read(ctx context.Context, id string) (spec.ArtifactContent, error) {
	c, err := o.fakeOpener.Read(ctx, id)
	c.Archived = true
	return c, err
}

// Opening an archived artifact, also to edit it, never says that it takes a
// version: post would refuse it.
func TestOpeningAnArchivedArtifactSaysToStartAnother(t *testing.T) {
	id := kernel.NewID("t")
	for _, edit := range []bool{false, true} {
		o := &archivedOpener{fakeOpener{readable: map[string]bool{id: true}, editNow: spec.OpenEditable}}
		out, err := OpenFor(context.Background(), o, Ask{Ref: id, Edit: edit})
		if err != nil {
			t.Fatal(err)
		}
		if out.Status != spec.OpenReadable || !strings.Contains(out.Next, "archived") || !strings.Contains(out.Next, "new artifact") {
			t.Errorf("edit %v: %s, %q", edit, out.Status, out.Next)
		}
	}
}
