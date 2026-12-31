package storetest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func draftTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"DraftsKeepBothTexts": testDraftsKeepBothTexts,
		"DraftsOldAndNewApps": testDraftsOfOldAndNewApps,
		"DraftFirstSaveAgain": testDraftFirstSaveAgain,
		"DraftOldAppPublish":  testDraftOldAppPublish,
		"DraftOldAppMoved":    testDraftOldAppMoved,
		"DraftDiscardUnseen":  testDraftDiscardUnseen,
		"DraftImportedAgain":  testDraftImportedAgain,
		"DraftBaseVersion":    testDraftBaseVersion,
		"PutBackOldFileNames": testPutBackOldFileNames,
		"PutBack":             testPutBack,
		"LostDrawingPicture":  testLostDrawingPicture,
		"OldNotesGetLines":    testOldNotesGetLines,
		"OldAppPublish":       testOldAppPublish,
		"OldAppKnownBase":     testOldAppPublishKnownBase,
		"DraftIDOfTwoOwners":  testDraftIDOfTwoOwners,
	}
}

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
	_, err = lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: first.ID})
	must(t, err)
	newer, err := save("", canvas, "brand new work")
	must(t, err)
	if _, err := lib.SaveDraft(ctx, owner, library.DraftInput{ID: first.ID, ArtifactID: canvas, Title: "Notes", Body: "old tab",
		Revision: &first.Revision}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a save into a published draft: %v, want not found", err)
	}
	kept, err := save(first.ID, canvas, "old tab")
	must(t, err)
	holds(newer.ID, canvas, "brand new work")
	if kept.OtherDraft != newer.ID {
		t.Fatalf("the save names %q as the other draft, want %q", kept.OtherDraft, newer.ID)
	}
	holds(kept.ID, "", "old tab")
	if apart, err := save("", canvas, "another tab"); err != nil || apart.OtherDraft != newer.ID {
		t.Fatalf("a first save beside a draft: %+v %v", apart, err)
	}
	holds(newer.ID, canvas, "brand new work")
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

// testDraftsOfOldAndNewApps: an app before 0.3.2 names no revision. Its save
// is taken, and text it may not have shown is kept in a draft of its own;
// its own text it replaces. A save that names an older revision is refused,
// and so is publishing one.
func testDraftsOfOldAndNewApps(t *testing.T, s Store) {
	haveAccount(s, owner)
	lib := library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
	canvas := ownerCanvas(t, s, "Notes").ID
	save := func(client, id, body string, from *int64) (library.DraftOutput, error) {
		return lib.SaveDraft(ctx, owner, library.DraftInput{ID: id, ArtifactID: canvas, Title: "Notes", Body: body, Revision: from, ClientID: client})
	}
	drafts := func(want ...string) { t.Helper(); draftsAre(t, s, lib, canvas, want...) }
	none := int64(0)
	first, err := save("browser", "", "browser one", &none)
	must(t, err)

	old, err := save("old phone", first.ID, "phone one", nil)
	must(t, err)
	drafts("canvas: phone one", ": browser one")
	if aside, err := s.Library().GetDraft(ctx, owner, old.OtherDraft); err != nil || aside.Body != "browser one" || old.ID != first.ID {
		t.Fatalf("saved %+v, set aside %+v %v", old, aside, err)
	}
	if again, err := save("old phone", first.ID, "phone two", nil); err != nil || again.OtherDraft != "" {
		t.Fatalf("a save over its own text: %+v %v", again, err)
	}
	drafts("canvas: phone two", ": browser one")

	if _, err := save("browser", first.ID, "browser two", &first.Revision); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a save from an older revision: %v, want conflict", err)
	}
	if _, err := save("browser", "", "browser two", &none); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a first save beside a draft: %v, want conflict", err)
	}
	publish := func(client string, from int64) error {
		_, err := lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: first.ID, Revision: from, ClientID: client})
		return err
	}
	if err := publish("browser", first.Revision); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("publishing an older revision: %v, want conflict", err)
	}

	seen, err := lib.Draft(ctx, owner, first.ID)
	must(t, err)
	mine, err := save("browser", first.ID, "browser two", &seen.Revision)
	must(t, err)
	if err := publish("old phone", 0); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an old app publishing text saved after its own: %v, want conflict", err)
	}
	_, err = save("old phone", first.ID, "phone three", nil)
	must(t, err)
	_, err = save("other old phone", first.ID, "other phone", nil)
	must(t, err)
	drafts("canvas: other phone", ": browser one", ": browser two", ": phone three")
	if err := publish("browser", mine.Revision); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("publishing replaced text: %v, want conflict", err)
	}
	must(t, publish("other old phone", 0))
	drafts(": browser one", ": browser two", ": phone three")

	// The old phone still names the draft that is published now.
	_, err = save("old phone", first.ID, "phone four", nil)
	must(t, err)
	drafts("canvas: phone four", ": browser one", ": browser two", ": phone three")
	must(t, lib.Delete(ctx, owner, canvas))
	_, err = save("old phone", first.ID, "phone five", nil)
	must(t, err)
	drafts(": phone five", ": browser one", ": browser two", ": phone three")
}

// draftsAre checks the owner's drafts, each "canvas: body", or ": body" for
// a draft of a new canvas.
func draftsAre(t *testing.T, s Store, lib *library.Service, canvas string, want ...string) {
	t.Helper()
	list, err := lib.Drafts(ctx, owner)
	must(t, err)
	got := make([]string, 0, len(list.Drafts))
	for _, d := range list.Drafts {
		full, err := s.Library().GetDraft(ctx, owner, d.ID)
		must(t, err)
		got = append(got, strings.Replace(d.ArtifactID, canvas, "canvas", 1)+": "+full.Body)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("drafts %q, want %q", got, want)
	}
}

// Two accounts have a draft with the same id: each reads, saves and discards
// its own, and the server keeps the text of both.
func testDraftIDOfTwoOwners(t *testing.T, s Store) {
	lib := s.Library()
	const other = kernel.OwnerID("o_other")
	draft := func(who kernel.OwnerID) *library.Draft {
		return &library.Draft{ID: "d_same", Owner: who, Body: "of " + string(who), Live: true, Revision: 1, CreatedAt: t0, UpdatedAt: t0}
	}
	reads := func(who kernel.OwnerID, body string) {
		t.Helper()
		d, err := lib.GetDraft(ctx, who, "d_same")
		must(t, err)
		if d.Owner != who || d.Body != body {
			t.Fatalf("the draft of %s: %+v, want %q", who, d, body)
		}
	}
	must(t, lib.CreateDraft(ctx, draft(owner)))
	must(t, lib.CreateDraft(ctx, draft(other)))
	if err := lib.CreateDraft(ctx, draft(owner)); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a second draft of one account with the id: %v, want a conflict", err)
	}

	var after library.DraftRef
	var kept []kernel.OwnerID
	for range 2 {
		refs, err := lib.ListDraftsToKeep(ctx, t0, after, 1)
		must(t, err)
		if len(refs) != 1 {
			t.Fatalf("after %+v: %+v, want one draft to keep", after, refs)
		}
		after = refs[0]
		kept = append(kept, after.Owner)
	}
	if !slices.Equal(kept, []kernel.OwnerID{owner, other}) {
		t.Fatalf("drafts to keep of %v, one at a time; want both accounts", kept)
	}

	changed := draft(other)
	changed.Body = "changed"
	must(t, lib.UpdateDraft(ctx, changed))
	reads(owner, "of o_1")
	reads(other, "changed")
	must(t, lib.DeleteDraft(ctx, other, "d_same"))
	if _, err := lib.GetDraft(ctx, other, "d_same"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the discarded draft: %v, want not found", err)
	}
	reads(owner, "of o_1")
}
