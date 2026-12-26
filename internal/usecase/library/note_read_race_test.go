package library_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Another reader keeps the cleared draft after the first reader looked up
// the canvas, but before it checks for unkept text.
type keepAfterLookup struct {
	library.Store
	keep func()
}

func (s *keepAfterLookup) GetThreadRow(c context.Context, o kernel.OwnerID, id string) (*library.ThreadRow, error) {
	row, err := s.Store.GetThreadRow(c, o, id)
	if err == nil && s.keep != nil {
		keep := s.keep
		s.keep = nil
		keep()
	}
	return row, err
}

func TestConcurrentKeepDropsClearedFirstLine(t *testing.T) {
	for _, path := range []string{"copy", "agent-copy", "agent-read"} {
		t.Run(path, func(t *testing.T) {
			n := setupNotes(t)
			n.typed(t, "", "Old first line")
			n.rest(t, library.KeepAfter)
			n.typed(t, "", "")
			store := &keepAfterLookup{Store: n.Store.Library(), keep: func() {
				mustOK(t, n.Library.KeepNote(ctx, n.owner, n.art))
			}}
			lib := library.NewService(library.Deps{Store: store, Clock: n.Clock, Permissions: n.Permission})
			var snap library.Snapshot
			var err error
			switch path {
			case "copy":
				snap, err = lib.Snapshot(ctx, n.owner, n.art, 0)
			case "agent-copy":
				snap, err = lib.AgentSnapshot(ctx, n.ed, n.art)
			case "agent-read":
				got, readErr := lib.ReadArtifact(ctx, n.ed, n.art, "")
				mustOK(t, readErr)
				snap.Title, snap.Version, snap.Summary = got.Artifact.Title, got.Version, got.Posts[0].Summary
			}
			mustOK(t, err)
			same(t, "cleared note", []any{snap.Title, snap.Version, snap.Summary}, []any{"Untitled canvas", 2, ""})
		})
	}
}

func TestConcurrentKeepRefreshesTheTitleOfAnExportAndThread(t *testing.T) {
	for _, read := range []string{"export", "thread"} {
		t.Run(read, func(t *testing.T) {
			n := setupNotes(t)
			n.typed(t, "", "Old first line")
			n.rest(t, library.KeepAfter)
			n.typed(t, "", "")
			svc := serviceWithStore(n.fixture, &busyStore{Store: n.Store.Library(), before: func() {
				mustOK(t, n.Library.KeepNote(ctx, n.owner, n.art))
				mustOK(t, n.Library.Rename(ctx, n.owner, n.art, "New name"))
			}})
			if read == "export" {
				out, err := svc.Export(ctx, n.owner, n.art, 0)
				mustOK(t, err)
				same(t, "export", []any{out.Title, out.Version, out.Body}, []any{"New name", 2, ""})
				return
			}
			v, err := svc.ThreadView(ctx, n.owner, n.art)
			mustOK(t, err)
			same(t, "thread", []any{v.Thread.Title, v.Thread.Posts, v.Posts[1].Summary}, []any{"New name", 2, ""})
		})
	}
}

func TestConcurrentKeepDoesNotBorrowTheNextTitle(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "", "Old first line")
	n.rest(t, library.KeepAfter)
	n.typed(t, "", "")
	store := &busyStore{Store: n.Store.Library(), after: func() {
		n.typed(t, "", "A later first line")
		mustOK(t, n.Library.KeepNote(ctx, n.owner, n.art))
	}}
	svc := serviceWithStore(n.fixture, &keepAfterLookup{Store: store, keep: func() {
		mustOK(t, n.Library.KeepNote(ctx, n.owner, n.art))
	}})
	snap, err := svc.Snapshot(ctx, n.owner, n.art, 0)
	mustOK(t, err)
	same(t, "title of the version read", []any{snap.Title, snap.Version, snap.Summary}, []any{"Untitled canvas", 2, ""})
}
