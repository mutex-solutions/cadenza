package library_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// savedBeforeLock has another window save the note after this call read and
// rendered it, right before this call's transaction takes its locks.
type savedBeforeLock struct {
	library.Store
	save func()
}

func (s *savedBeforeLock) InTx(ctx context.Context, fn func(library.Repo) error) error {
	runOnce(&s.save)
	return s.Store.InTx(ctx, fn)
}

// The text a refused save would have covered is a version, whenever it came.
func TestALateSaveKeepsTheTextSavedRightBeforeItsLock(t *testing.T) {
	for name, older := range map[string]bool{"from the latest text": false, "from an older text": true} {
		t.Run(name, func(t *testing.T) {
			n := setupNotes(t)
			n.typed(t, "Plan", "start")
			from := n.rev
			if older {
				n.typed(t, "Plan", "second")
			}
			lib := serviceWithStore(n.fixture, &savedBeforeLock{Store: n.Store.Library(), save: func() { n.typed(t, "Plan", "from the laptop") }})
			_, err := lib.SaveDraft(ctx, n.owner, library.DraftInput{ID: n.draft, Title: "Plan", Body: "from the phone", Revision: &from, Live: true})
			if !kernel.Is(err, kernel.KindConflict) {
				t.Fatalf("a save from an older revision: %v, want a conflict", err)
			}
			d, err := n.Library.Draft(ctx, n.owner, n.draft)
			mustOK(t, err)
			n.art = d.ArtifactID
			same(t, "the draft", d.Body, "from the laptop")
			n.wantTexts(t, "after the refusal", "from the laptop")
		})
	}
}

// Who opens a note is not refused because its owner is typing.
func TestReadingANoteWhileItsOwnerSaves(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	n.typed(t, "Plan", "two")
	lib := serviceWithStore(n.fixture, &savedBeforeLock{Store: n.Store.Library(), save: func() { n.typed(t, "Plan", "three") }})
	got, err := lib.ReadArtifact(ctx, n.ed, n.art, "")
	mustOK(t, err)
	same(t, "what the agent reads", got.Posts[0].Summary, "three")
	n.wantTexts(t, "after it", "one", "three")
}

// A new note that becomes a canvas while the next words are on their way
// has the same revision: those words are saved.
func TestASaveWhileItsNoteBecomesACanvas(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	from := n.rev
	lib := serviceWithStore(n.fixture, &savedBeforeLock{Store: n.Store.Library(), save: func() { n.rest(t, library.KeepAfter) }})
	_, err := lib.SaveDraft(ctx, n.owner, library.DraftInput{ID: n.draft, Title: "Plan", Body: "one two", Revision: &from, Live: true})
	if n.art == "" {
		t.Fatal("the note is no canvas yet")
	}
	mustOK(t, err)
	d, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	same(t, "the draft", d.Body, "one two")
}
