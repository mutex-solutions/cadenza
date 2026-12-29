package library_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (f *fixture) lastEvent(t *testing.T) int64 {
	t.Helper()
	seq, err := f.Store.Events().MaxSeq(ctx)
	mustOK(t, err)
	return seq
}

// A save of what the draft already holds leaves it as it is, and tells nobody.
func TestASaveThatChangesNothingWritesNothing(t *testing.T) {
	n := setupNotes(t)
	first := n.typed(t, "List", "milk")
	n.rest(t, library.KeepAfter)
	was, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	seq := n.lastEvent(t)
	for range 3 {
		if out := n.typed(t, "List", "milk"); out.Revision != first.Revision || out.UpdatedAt != first.UpdatedAt || out.ArtifactID != was.ArtifactID {
			t.Fatalf("saved again: %+v, want %+v", out, first)
		}
	}
	is, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	if is.Dirty || is.Revision != was.Revision {
		t.Errorf("the draft was %+v, is %+v", was, is)
	}
	if now := n.lastEvent(t); now != seq {
		t.Errorf("%d events for nothing", now-seq)
	}
	if out := n.typed(t, "List", "milk, eggs"); out.Revision == first.Revision || n.lastEvent(t) == seq {
		t.Errorf("a new text: %+v, and %d events", out, n.lastEvent(t)-seq)
	}
	if out := n.typed(t, "Shopping", "milk, eggs"); out.Title != "Shopping" {
		t.Errorf("a new title: %+v", out)
	}
}

// What a save says besides the text counts too: the version it was made from,
// and that the server may keep it.
func TestASaveOfTheSameTextCanChangeTheDraft(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Plan", "first").ArtifactID
	in := library.DraftInput{ArtifactID: id, Title: "Plan", Body: "second"}
	out, err := f.Library.SaveDraft(ctx, f.owner, in)
	mustOK(t, err)
	in = library.DraftInput{ID: out.ID, Title: "Plan", Body: "second", Revision: &out.Revision, BaseVersion: 1}
	based, err := f.Library.SaveDraft(ctx, f.owner, in)
	mustOK(t, err)
	in.Revision, in.Live = &based.Revision, true
	live, err := f.Library.SaveDraft(ctx, f.owner, in)
	mustOK(t, err)
	d, err := f.Library.Draft(ctx, f.owner, out.ID)
	mustOK(t, err)
	if based.Revision == out.Revision || live.Revision == based.Revision || d.BaseVersion != 1 || !d.Live {
		t.Errorf("the revisions %d, %d, %d and the draft %+v", out.Revision, based.Revision, live.Revision, d)
	}
}

// An app from before 0.3.2, which names no revision, publishes a text another
// one wrote once it saved the same.
func TestAnOlderAppPublishesATextItSavedUnchanged(t *testing.T) {
	f := setup(t)
	first, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Plan", Body: "same", ClientID: "browser"})
	mustOK(t, err)
	publish := func() error {
		_, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: first.ID, ClientID: "phone"})
		return err
	}
	wantKind(t, "before it saved", publish(), kernel.KindConflict, "save your text again")
	f.Clock.Advance(time.Second)
	_, err = f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ID: first.ID, Title: "Plan", Body: "same", ClientID: "phone"})
	mustOK(t, err)
	mustOK(t, publish())
}
