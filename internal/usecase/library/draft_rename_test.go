package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestRenameWaitingDraft(t *testing.T) {
	for _, tc := range []struct {
		name, title, want string
		renames           []string
	}{
		{"text only", "Old", "New", []string{"New"}},
		{"edited", "Mine", "Mine", []string{"New"}},
		{"back", "Old", "Old", []string{"New", "Old"}},
		{"back after matching my edit", "New", "Old", []string{"New", "Old"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			id := f.canvas(t, "Old", "first").ArtifactID
			saved, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: id, Title: tc.title, Body: "second"})
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range tc.renames {
				if err := f.Library.Rename(ctx, f.owner, id, name); err != nil {
					t.Fatal(err)
				}
			}
			d, err := f.Library.Draft(ctx, f.owner, saved.ID)
			if err != nil || d.Title != tc.want || d.Body != "second" {
				t.Errorf("reopened draft: %q / %q, want %q / second: %v", d.Title, d.Body, tc.want, err)
			}
			if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision}); err != nil {
				t.Fatal(err)
			}
			v, err := f.Library.ThreadView(ctx, f.owner, id)
			if err != nil || v.Thread.Title != tc.want {
				t.Errorf("published title %q, want %q: %v", v.Thread.Title, tc.want, err)
			}
		})
	}
}

func TestRenameWithOpenDraft(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Old", "first").ArtifactID
	in := library.DraftInput{ArtifactID: id, Title: "Old", Body: "second", BaseVersion: 1}
	saved, err := f.Library.SaveDraft(ctx, f.owner, in)
	mustOK(t, err)
	mustOK(t, f.Library.Rename(ctx, f.owner, id, "New"))
	// Even an older app that only checks revisions must see the conflict.
	in.ID, in.Revision, in.Body, in.BaseVersion = saved.ID, &saved.Revision, "typing", 0
	for _, title := range []string{"Old", "typing a title"} {
		in.Title = title
		if _, err := f.Library.SaveDraft(ctx, f.owner, in); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("stale save with title %q: %v, want conflict", title, err)
		}
	}
	if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: saved.ID, Revision: saved.Revision}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("stale publish: %v, want conflict", err)
	}
	d, err := f.Library.Draft(ctx, f.owner, saved.ID)
	mustOK(t, err)
	if d.Title != "New" || d.Body != "second" || d.BaseVersion != 1 || d.Revision != saved.Revision+1 {
		t.Fatalf("after rename: %+v", d)
	}
}

func TestRenameBeforeUnversionedSave(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Old", "first").ArtifactID
	in := library.DraftInput{ArtifactID: id, Title: "Old", Body: "second", ClientID: "phone"}
	saved, err := f.Library.SaveDraft(ctx, f.owner, in)
	mustOK(t, err)
	mustOK(t, f.Library.Rename(ctx, f.owner, id, "New"))
	if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: saved.ID, ClientID: in.ClientID}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("publish without seeing the rename: %v, want conflict", err)
	}
	// Before 0.3.2 the app sent no revision. Keep both texts as for any unseen edit.
	in.ID, in.Body = saved.ID, "still typing"
	saved, err = f.Library.SaveDraft(ctx, f.owner, in)
	mustOK(t, err)
	other, err := f.Library.Draft(ctx, f.owner, saved.OtherDraft)
	mustOK(t, err)
	d, err := f.Library.Draft(ctx, f.owner, saved.ID)
	mustOK(t, err)
	if other.Title != "New" || other.Body != "second" || d.Body != "still typing" {
		t.Fatalf("legacy save: %+v, kept: %+v", d, other)
	}
}
