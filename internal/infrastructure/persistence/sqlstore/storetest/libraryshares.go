package storetest

import (
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Accepted shares appear as Shared with you rows, in pages, filters and
// counts; requests, declined shares and removed copies do not.
func testLibrarySharedShares(t *testing.T, s Store) {
	updated := fixtureNow
	accepted := addSharedCopy(t, s, sharedCopySpec{id: "c_accepted", title: "Onboarding flow Đón", delivery: sharingdomain.Accept, at: updated})
	addSharedCopy(t, s, sharedCopySpec{id: "c_request", title: "Request only", delivery: sharingdomain.AsRequest, at: updated.Add(time.Millisecond)})
	addSharedCopy(t, s, sharedCopySpec{id: "c_removed", title: "Removed share", delivery: sharingdomain.Accept, removed: true, at: updated.Add(2 * time.Millisecond)})
	now := kernel.Millis(updated)

	rows := sharedPage(t, s, library.Filter{Now: now})
	if len(rows) != 1 || rows[0].ID != accepted || rows[0].Title != "Onboarding flow Đón" ||
		rows[0].Author != permissiondomain.AuthorShared || rows[0].Posts != 2 || rows[0].SharedSlug != "slug-"+accepted {
		t.Fatalf("unfiltered shared rows: %+v", rows)
	}
	if g := rows[0].Groups(); g.Client != librarydomain.GroupShared || g.Author != librarydomain.GroupShared {
		t.Fatalf("shared groups: %+v", g)
	}
	checkSharedFilters(t, s, accepted, now)
	checkSharedCounts(t, s, now)
	checkSharedTiePages(t, s, updated)
	checkSharedSearchPastNewer(t, s, accepted, updated)
}

// A shared-row search sees a matching older copy even when newer copies do
// not match and one SQL page would hold only non-matches.
func checkSharedSearchPastNewer(t *testing.T, s Store, accepted string, at time.Time) {
	t.Helper()
	for i, id := range []string{"c_new_1", "c_new_2", "c_new_3"} {
		addSharedCopy(t, s, sharedCopySpec{id: id, title: "Unrelated " + id, delivery: sharingdomain.Accept,
			at: at.Add(time.Duration(i+1) * time.Millisecond)})
	}
	rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{
		Filter: library.Filter{Words: library.SearchWords("onboard"), Who: librarydomain.WhoShared}, Limit: 1})
	must(t, err)
	if len(rows) != 1 || rows[0].ID != accepted {
		t.Fatalf("shared search with one-row page: %+v", rows)
	}
}

// Accepted copies tied on updated_at page in byte order of their ids and
// never skip or repeat around a page boundary.
func checkSharedTiePages(t *testing.T, s Store, at time.Time) {
	t.Helper()
	for _, id := range []string{"c_0", "c_B", "c_a"} {
		addSharedCopy(t, s, sharedCopySpec{id: id, title: "Tie " + id, delivery: sharingdomain.Accept, at: at})
	}
	var got []string
	var after *library.Cursor
	for range 10 {
		rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: library.Filter{Who: librarydomain.WhoShared}, After: after, Limit: 1})
		must(t, err)
		if len(rows) == 0 {
			break
		}
		got = append(got, rows[0].ID)
		after = &library.Cursor{UpdatedAt: kernel.Millis(rows[0].UpdatedAt), ID: rows[0].ID}
	}
	want := []string{"c_accepted", "c_a", "c_B", "c_0"}
	if !slices.Equal(got, want) {
		t.Fatalf("shared tie pages: got %v, want %v", got, want)
	}
}

type sharedCopySpec struct {
	id, title string
	delivery  sharingdomain.Delivery
	removed   bool
	at        time.Time
}

func addSharedCopy(t *testing.T, s Store, spec sharedCopySpec) string {
	t.Helper()
	c := &sharing.Copy{ID: spec.id, Owner: "o_sender", Slug: "slug-" + spec.id, Audience: sharingdomain.AudiencePerson,
		Content:   sharing.CopyContent{Title: spec.title, Kind: librarydomain.KindPost, Author: "Mai", Version: 2},
		Origin:    sharing.CopyOrigin{Source: "other.example", ArtifactID: "t_remote", Version: 2, Author: "Mai", At: kernel.Millis(spec.at)},
		CreatedAt: fixtureNow, UpdatedAt: spec.at}
	if spec.removed {
		c.Remove(fixtureNow)
	}
	must(t, s.Sharing().CreateCopy(ctx, c))
	must(t, s.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, owner, spec.delivery, false, fixtureNow)))
	return c.ID
}

func sharedPage(t *testing.T, s Store, f library.Filter) []library.PageRow {
	t.Helper()
	rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: f, Limit: 50})
	must(t, err)
	return rows
}

func checkSharedFilters(t *testing.T, s Store, accepted string, now int64) {
	t.Helper()
	shared := sharedPage(t, s, library.Filter{Who: librarydomain.WhoShared, Now: now})
	if len(shared) != 1 || shared[0].ID != accepted {
		t.Fatalf("who=shared: %+v", shared)
	}
	if yours := sharedPage(t, s, library.Filter{Who: librarydomain.WhoYours, Now: now}); len(yours) != 0 {
		t.Fatalf("who=yours included a share: %+v", yours)
	}
	found := sharedPage(t, s, library.Filter{Words: library.SearchWords("onboard"), Now: now})
	if len(found) != 1 || found[0].ID != accepted {
		t.Fatalf("search found shared copy: %+v", found)
	}
	for _, q := range []string{"đón", "don"} {
		if got := sharedPage(t, s, library.Filter{Words: library.SearchWords(q), Now: now}); len(got) != 1 {
			t.Fatalf("search %q for a shared copy: %+v", q, got)
		}
	}
	if none := sharedPage(t, s, library.Filter{Words: library.SearchWords("nothing"), Now: now}); len(none) != 0 {
		t.Fatalf("search matched the share anyway: %+v", none)
	}
}

func checkSharedCounts(t *testing.T, s Store, now int64) {
	t.Helper()
	rows, err := s.Library().LibraryCounts(ctx, owner, library.Filter{Now: now})
	must(t, err)
	c := library.FoldCounts(rows)
	if c.Total != 1 || c.Matching != 1 || c.NeedsYou != 0 || c.Starred != 0 {
		t.Fatalf("unfiltered counts: %+v", c)
	}
	var author *library.GroupCount
	for i := range c.Authors {
		if c.Authors[i].Key == librarydomain.GroupShared {
			author = &c.Authors[i]
		}
	}
	if author == nil || author.Total != 1 || author.Matching != 1 {
		t.Fatalf("shared author group: %+v", c.Authors)
	}
	yours, err := s.Library().LibraryCounts(ctx, owner, library.Filter{Who: librarydomain.WhoYours, Now: now})
	must(t, err)
	if yc := library.FoldCounts(yours); yc.Total != 1 || yc.Matching != 0 {
		t.Fatalf("who=yours counts: %+v", yc)
	}
}
