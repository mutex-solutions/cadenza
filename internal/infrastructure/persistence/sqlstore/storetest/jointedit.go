package storetest

// Edits made from the same published version, including work continued
// on an older app that knows draft revisions but not canvas versions.

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func jointEditTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"JointEditOldPhone": testJointEditOldPhone,
	}
}

func testJointEditOldPhone(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	canvas := w.canvas()
	none := int64(0)
	second, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: canvas, BaseVersion: 1,
		Title: "Plan", Body: "published elsewhere", Revision: &none})
	must(t, err)
	_, err = w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: second.ID, Revision: second.Revision, BaseVersion: 1})
	must(t, err)

	// The other tab started at v1 and makes its first save after v2 went live.
	late, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: canvas, BaseVersion: 1,
		Title: "Plan", Body: "my changes", Revision: &none})
	must(t, err)
	phone, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: late.ID, ArtifactID: canvas, ClientID: "phone",
		Title: "Plan", Body: "finished on phone", Revision: &late.Revision})
	must(t, err)
	w.restart()
	_, err = w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: phone.ID, ClientID: "phone", Revision: phone.Revision})
	if !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("publishing a current draft revision based on v1: %v, want conflict", err)
	}
	if body, n := w.latest(canvas); n != 2 || body != "published elsewhere" {
		t.Errorf("live v%d %q, want v2 untouched", n, body)
	}
	w.holds(phone.ID, "finished on phone")
}
