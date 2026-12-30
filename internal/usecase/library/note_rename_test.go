package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestOnlyTheLatestNoteVersionShowsARename(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "First", "one")
	n.rest(t, library.KeepAfter)
	n.typed(t, "Second", "two")
	n.rest(t, library.KeepAfter)

	read := func(t *testing.T) []string {
		t.Helper()
		v, err := n.Library.ThreadView(ctx, n.owner, n.art)
		mustOK(t, err)
		var lines []string
		for _, p := range v.Posts {
			lines = append(lines, p.Title+": "+p.Summary)
		}
		return lines
	}
	same(t, "before rename", read(t), []string{"First: one", "Second: two"})
	mustOK(t, n.Library.Rename(ctx, n.owner, n.art, "Weekend"))
	t.Run("app versions", func(t *testing.T) {
		same(t, "reopened", read(t), []string{"First: one", "Weekend: two"})
	})
	for version, want := range []string{"Weekend: two", "First: one", "Weekend: two"} {
		t.Run("copy", func(t *testing.T) {
			s, err := n.Library.Snapshot(ctx, n.owner, n.art, version)
			mustOK(t, err)
			same(t, "heading", s.Title+": "+s.Summary, want)
			same(t, "post", s.Post.Title+": "+s.Post.Summary, want)
		})
	}
	d, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	n.rev = d.Revision
	n.typed(t, d.Title, "three")
	n.rest(t, library.KeepAfter)
	same(t, "after another edit", read(t), []string{"First: one", "Second: two", "Weekend: three"})
}
