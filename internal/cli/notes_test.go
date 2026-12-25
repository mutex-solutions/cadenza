package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An agent and a canvas that saves itself, through the real commands: what
// `cadenza open` gives is what the person has written, as a version, and a
// post made without their latest letters is refused.
func TestAnAgentWorksOnACanvasThatSavesItself(t *testing.T) {
	w := newWorld(t)
	w.login()
	ctx := context.Background()
	_, err := w.Permission.SetLevel(ctx, w.owner, permissiondomain.LevelEverything)
	must(t, err)
	draft, rev := "", int64(0)
	typed := func(body string) {
		t.Helper()
		out, err := w.Library.SaveDraft(ctx, w.owner, library.DraftInput{ID: draft, Title: "Trip", Body: body, Revision: &rev, Live: true})
		must(t, err)
		draft, rev = out.ID, out.Revision
	}
	typed("Pack the")
	kept, err := w.Library.PublishDraft(ctx, w.owner, library.PublishDraftInput{ID: draft, Revision: rev, Keep: true})
	must(t, err)
	art := kept.ArtifactID
	typed("Pack the tent")

	_, _ = w.as("other", "open", art, "--edit", "--reason", "to add the food")
	reqs, err := w.Permission.Requests(ctx, w.owner)
	must(t, err)
	must(t, w.Permission.DecideRequest(ctx, w.owner, reqs.Requests[0].ID, permissiondomain.DecisionAllowEdit))
	got, code := w.as("other", "open", art, "--edit")
	eq(t, "open gives what is written as version 2", []any{code, got["version"], w.remembered("other", art)}, []any{0, float64(2), "2"})
	v, err := w.Library.ThreadView(ctx, w.owner, art)
	must(t, err)
	eq(t, "version 2 is the person's text", v.Posts[len(v.Posts)-1].Summary, "Pack the tent")

	typed("Pack the tent and the stove")
	_, code = w.as("other", "post", "--title", "Trip", "--artifact", art, "plan.md")
	eq(t, "a post made without the latest letters", []any{code != 0, strings.Contains(w.stderr.String(), "version 3, added by your human"),
		strings.Contains(w.stderr.String(), "cadenza open "+art)}, []any{true, true, true})
	got, code = w.as("other", "open", art)
	eq(t, "open again", []any{code, got["version"]}, []any{0, float64(3)})
	four, code := w.as("other", "post", "--title", "Trip", "--artifact", art, "plan.md")
	eq(t, "made from version 3", []any{code, four["version"]}, []any{0, float64(4)})
	d, err := w.Library.Draft(ctx, w.owner, draft)
	must(t, err)
	eq(t, "the text now is the agent's version", []any{strings.Contains(d.Body, "by other"), d.Dirty, d.BaseVersion}, []any{true, false, 4})
}
