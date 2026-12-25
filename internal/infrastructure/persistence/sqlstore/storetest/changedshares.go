package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The library and its search follow a received copy: when its sender updates
// it, when the person hides it and takes that back, when it is taken back, and
// when what it held is deleted.
func testChangedShares(t *testing.T, s Store) {
	id := addSharedCopy(t, s, sharedCopySpec{id: "c_moves", title: "Old pier", delivery: sharingdomain.Accept, at: fixtureNow})
	finds := func(when, word string, n int) {
		t.Helper()
		f := library.Filter{Who: librarydomain.WhoShared, Words: library.SearchWords(word)}
		rows := sharedPage(t, s, f)
		counts, err := s.Library().LibraryCounts(ctx, owner, f)
		must(t, err)
		if c := library.FoldCounts(counts); len(rows) != n || c.Matching != n {
			t.Errorf("%s: a search for %q finds %d and counts %d, want %d", when, word, len(rows), c.Matching, n)
		}
	}
	finds("received", "pier", 1)

	c, err := s.Sharing().GetCopy(ctx, id)
	must(t, err)
	later := fixtureNow.Add(time.Hour)
	// A new content, not the copy's own changed in place: an update with nothing new keeps the copy's time.
	content, origin := c.Content, c.Origin
	content.Title, content.Version, origin.Version = "New quay", 5, 5
	must(t, c.Replace(content, origin, later))
	must(t, s.Sharing().UpdateCopy(ctx, c))
	finds("updated", "pier", 0)
	finds("updated", "quay", 1)
	if rows := sharedPage(t, s, library.Filter{Who: librarydomain.WhoShared}); len(rows) != 1 || rows[0].Title != "New quay" ||
		rows[0].Posts != 5 || !rows[0].UpdatedAt.Equal(later) {
		t.Errorf("the row after the update: %+v", rows)
	}

	r, err := s.Sharing().GetRecipient(ctx, id, owner)
	must(t, err)
	r.Hide(later)
	must(t, s.Sharing().UpdateRecipient(ctx, r))
	finds("hidden", "quay", 0)
	must(t, r.Undo(later))
	must(t, s.Sharing().UpdateRecipient(ctx, r))
	finds("shown again", "quay", 1)

	must(t, s.Sharing().RemoveCopy(ctx, id, later))
	finds("taken back", "quay", 0)
	must(t, s.Sharing().InTx(ctx, func(r sharing.Repo) error {
		_, err := r.PurgeCopy(ctx, sharing.RemovedCopy{ID: id, Owner: kernel.OwnerID("o_sender")}, nil, library.ContentFiles{})
		return err
	}))
	finds("deleted", "quay", 0)
}
