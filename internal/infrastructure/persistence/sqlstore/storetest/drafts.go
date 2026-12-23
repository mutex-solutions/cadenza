package storetest

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testDraftsKeepBothTexts: two editors of one canvas never replace each
// other's draft unless a save names it, whether one was left behind by a
// publish or both save for the first time at once.
func testDraftsKeepBothTexts(t *testing.T, s Store) {
	lib := library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
	save := func(id, canvas, body string) (library.DraftOutput, error) {
		return lib.SaveDraft(ctx, owner, library.DraftInput{ID: id, ArtifactID: canvas, Title: "Notes", Body: body})
	}
	holds := func(id, canvas, body string) {
		t.Helper()
		d, err := s.Library().GetDraft(ctx, owner, id)
		must(t, err)
		if d.Body != body || d.ArtifactID != canvas {
			t.Fatalf("draft %s of %q holds %q, want %q of %q", id, d.ArtifactID, d.Body, body, canvas)
		}
	}

	canvas := ownerCanvas(t, s, "Notes").ID
	first, err := save("", canvas, "round one")
	must(t, err)
	_, err = lib.PublishDraft(ctx, owner, first.ID)
	must(t, err)
	newer, err := save("", canvas, "brand new work")
	must(t, err)
	if _, err := save(first.ID, canvas, "old tab"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a save into a published draft: %v, want not found", err)
	}
	kept, err := save("", canvas, "old tab")
	must(t, err)
	holds(newer.ID, canvas, "brand new work")
	if kept.OtherDraft != newer.ID {
		t.Fatalf("the save names %q as the other draft, want %q", kept.OtherDraft, newer.ID)
	}
	holds(kept.ID, "", "old tab")
	_, err = save(newer.ID, canvas, "old tab")
	must(t, err)
	holds(newer.ID, canvas, "old tab")

	ids, outs, errs := make([]string, racePairs), make([]library.DraftOutput, raceCalls), make([]error, raceCalls)
	for i := range ids {
		ids[i] = ownerCanvas(t, s, fmt.Sprintf("Canvas %d", i)).ID
	}
	text := func(i int) string { return fmt.Sprintf("text %d", i) }
	side := func(k int) func(int) {
		return func(p int) { outs[2*p+k], errs[2*p+k] = save("", ids[p], text(2*p+k)) }
	}
	raceSides(side(0), side(1))
	for i, out := range outs {
		must(t, errs[i])
		if out.OtherDraft == "" {
			holds(out.ID, ids[i/2], text(i))
			continue
		}
		holds(out.ID, "", text(i))
		if out.OtherDraft != outs[i^1].ID {
			t.Fatalf("save %d names %q as the other draft, want %q", i, out.OtherDraft, outs[i^1].ID)
		}
	}
}
