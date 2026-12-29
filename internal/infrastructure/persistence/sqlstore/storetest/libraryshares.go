package storetest

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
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
	checkSharedSender(t, s, rows[0])
	if g := rows[0].Groups(); g.Client != librarydomain.GroupShared || g.Author != librarydomain.GroupShared {
		t.Fatalf("shared groups: %+v", g)
	}
	checkSharedFilters(t, s, accepted, now)
	checkSharedCounts(t, s, now)
	checkSharedTiePages(t, s, updated)
	checkSharedSearchPastNewer(t, s, accepted, updated)
	checkSharedSearchReadsAll(t, s, accepted, updated)
}

// A copy's row says who sent it, also before they have a name here.
func checkSharedSender(t *testing.T, s Store, before library.PageRow) {
	t.Helper()
	if f := before.From; f == nil || *f != (library.SharedBy{ID: "o_sender"}) || before.Role != "" {
		t.Errorf("sent by somebody without a name: %+v, role %q", f, before.Role)
	}
	must(t, s.Sharing().SaveProfile(ctx, sharingdomain.Profile{Owner: "o_sender", Handle: "mai", Name: "Mai Tran"}))
	for _, q := range []library.PageQuery{{Limit: 50}, {Limit: 50, After: &library.Cursor{UpdatedAt: before.UpdatedAt.UnixMilli() + 1, ID: "z"}},
		{Limit: 50, Filter: library.Filter{Words: library.SearchWords("onboard")}}} {
		rows, err := s.Library().LibraryPage(ctx, owner, q)
		must(t, err)
		if len(rows) != 1 || rows[0].From == nil || *rows[0].From != (library.SharedBy{ID: "o_sender", Handle: "mai", Name: "Mai Tran"}) {
			t.Errorf("sent by Mai, asked with %+v: %+v", q, rows)
		}
	}
}

// A search and its count reach a copy behind more newer ones than are read at
// once, and pages go on past them.
func checkSharedSearchReadsAll(t *testing.T, s Store, accepted string, at time.Time) {
	t.Helper()
	const newer = 1000
	must(t, s.Sharing().InTx(ctx, func(r sharing.Repo) error {
		for i := range newer {
			c := sharedCopy(sharedCopySpec{id: fmt.Sprintf("c_many_%04d", i), title: "Unrelated", at: at.Add(time.Duration(10+i) * time.Millisecond)})
			if err := r.CreateCopy(ctx, c); err != nil {
				return err
			}
			if err := r.CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, owner, sharingdomain.Accept, false, fixtureNow)); err != nil {
				return err
			}
		}
		return nil
	}))
	find := library.Filter{Words: library.SearchWords("onboard"), Who: librarydomain.WhoShared}
	if rows := sharedPage(t, s, find); len(rows) != 1 || rows[0].ID != accepted {
		t.Errorf("search past %d newer copies: got %d rows, want the oldest copy", newer, len(rows))
	}
	counts, err := s.Library().LibraryCounts(ctx, owner, find)
	must(t, err)
	if c := library.FoldCounts(counts); c.Matching != 1 {
		t.Errorf("count past %d newer copies: matching %d, want 1", newer, c.Matching)
	}
	find.Words = library.SearchWords("unrelated")
	counts, err = s.Library().LibraryCounts(ctx, owner, find)
	must(t, err)
	if c := library.FoldCounts(counts); c.Matching != newer+3 {
		t.Errorf("count of a word most copies have: %d, want %d", c.Matching, newer+3)
	}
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
	checkSharedCountHandedOver(t, s)
}

// The first page counts every copy on its way, past a full page, and the counts
// are the same with that count as without it. A later page starts after some
// copies, so it counts none.
func checkSharedCountHandedOver(t *testing.T, s Store) {
	t.Helper()
	counts := func(f library.Filter) library.Counts {
		t.Helper()
		rows, err := s.Library().LibraryCounts(ctx, owner, f)
		must(t, err)
		return library.FoldCounts(rows)
	}
	for _, words := range []string{"", "unrelated"} {
		f := library.Filter{Words: library.SearchWords(words)}
		want := counts(f)
		f.Received = &library.ReceivedCount{}
		rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: f, Limit: 1})
		must(t, err)
		if len(rows) != 1 || !f.Received.Known || f.Received.Matching != want.Matching || f.Received.Total != want.Total || want.Matching < 3 {
			t.Fatalf("%q: the page counted %+v on the way to %d rows, want %+v", words, *f.Received, len(rows), want)
		}
		if got := counts(f); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: counts with the page's count: %+v, want %+v", words, got, want)
		}
		f.Received = &library.ReceivedCount{}
		after := &library.Cursor{UpdatedAt: kernel.Millis(rows[0].UpdatedAt), ID: rows[0].ID}
		_, err = s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: f, After: after, Limit: 1})
		must(t, err)
		if f.Received.Known {
			t.Errorf("%q: a later page counted %+v", words, *f.Received)
		}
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

// Copies of one original are one row in the inbox, the library and its counts,
// chosen before a page is cut: an accepted one before a request, then the
// newest version, the first received and the lowest id by bytes. A copy whose
// original isn't known stands for itself.
func testOneRowPerOriginal(t *testing.T, s Store) {
	at := fixtureNow
	later := at.Add(time.Minute)
	yes, ask := sharingdomain.Accept, sharingdomain.AsRequest
	for _, c := range []sharedCopySpec{
		{id: "c_1_new", original: "t_1", delivery: yes, version: 3, at: at, receivedAt: later},
		{id: "c_1_old", original: "t_1", delivery: yes, version: 2, at: later},
		{id: "c_1_ask", original: "t_1", delivery: ask, version: 9, at: later},
		{id: "c_1_gone", original: "t_1", delivery: yes, version: 9, at: later, removed: true},
		{id: "c_2_first", original: "t_2", delivery: ask, version: 1, at: at},
		{id: "c_2_newer", original: "t_2", delivery: ask, version: 5, at: later, receivedAt: later},
		{id: "c_3_a", original: "t_3", delivery: yes, at: at},
		{id: "c_3_B", original: "t_3", delivery: yes, at: at},
		{id: "c_4_dropped", original: "t_4", delivery: sharingdomain.Drop, at: later},
	} {
		addSharedCopy(t, s, c)
	}
	var inbox []string
	var after *sharing.SharedCursor
	for range 5 {
		rows, err := s.Sharing().ListShared(ctx, owner, "o_sender", after, 1)
		must(t, err)
		if len(rows) == 0 {
			break
		}
		inbox = append(inbox, rows[0].ID)
		after = &sharing.SharedCursor{ReceivedAt: rows[0].ReceivedAt, ID: rows[0].ID}
	}
	if want := []string{"c_1_new", "c_3_B", "c_2_first"}; !slices.Equal(inbox, want) {
		t.Fatalf("inbox %v, want %v", inbox, want)
	}
	var page []string
	for _, r := range sharedPage(t, s, library.Filter{Who: librarydomain.WhoShared}) {
		page = append(page, r.ID)
	}
	if want := []string{"c_3_B", "c_1_new"}; !slices.Equal(page, want) {
		t.Fatalf("library %v, want %v", page, want)
	}
	counts, err := s.Library().LibraryCounts(ctx, owner, library.Filter{})
	must(t, err)
	if c := library.FoldCounts(counts); c.Total != 2 {
		t.Fatalf("library counts %+v, want 2", c)
	}
	received, err := s.Sharing().ListReceived(ctx, owner, "o_sender")
	must(t, err)
	if len(received) != 8 {
		t.Fatalf("received %d copies, want all 8 that are not removed", len(received))
	}
	if other, err := s.Sharing().ListReceived(ctx, owner, "o_other"); err != nil || len(other) != 0 {
		t.Fatalf("received from someone else: %+v %v", other, err)
	}
	unknown(t, s)
}

// unknown checks two copies that don't say what they are copies of.
func unknown(t *testing.T, s Store) {
	t.Helper()
	for _, id := range []string{"c_x", "c_y"} {
		c := &sharing.Copy{ID: id, Owner: "o_old", Slug: "slug-" + id, Audience: sharingdomain.AudiencePerson, CreatedAt: fixtureNow, UpdatedAt: fixtureNow}
		must(t, s.Sharing().CreateCopy(ctx, c))
		must(t, s.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(id, owner, sharingdomain.Accept, false, fixtureNow)))
	}
	if rows, err := s.Sharing().ListShared(ctx, owner, "o_old", nil, 10); err != nil || len(rows) != 2 {
		t.Fatalf("copies of unknown originals: %+v %v", rows, err)
	}
}

type sharedCopySpec struct {
	id, title string
	delivery  sharingdomain.Delivery
	removed   bool
	at        time.Time
	// original is the artifact it is a copy of ("" for one of its own), at
	// version; receivedAt is fixtureNow when unset.
	original   string
	version    int
	receivedAt time.Time
}

func (s sharedCopySpec) of() string {
	if s.original != "" {
		return s.original
	}
	return "t_" + s.id
}

func addSharedCopy(t *testing.T, s Store, spec sharedCopySpec) string {
	t.Helper()
	if spec.receivedAt.IsZero() {
		spec.receivedAt = fixtureNow
	}
	c := sharedCopy(spec)
	must(t, s.Sharing().CreateCopy(ctx, c))
	must(t, s.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, owner, spec.delivery, false, spec.receivedAt)))
	return c.ID
}

// sharedCopy is the copy of spec, not stored yet.
func sharedCopy(spec sharedCopySpec) *sharing.Copy {
	if spec.version == 0 {
		spec.version = 2
	}
	c := &sharing.Copy{ID: spec.id, Owner: "o_sender", Slug: "slug-" + spec.id, Audience: sharingdomain.AudiencePerson,
		Content:   sharing.CopyContent{Title: spec.title, Kind: librarydomain.KindPost, Version: 2},
		Origin:    sharing.CopyOrigin{Source: "other.example", ArtifactID: spec.of(), Version: spec.version, At: kernel.Millis(spec.at)},
		CreatedAt: fixtureNow, UpdatedAt: spec.at}
	if spec.removed {
		c.Remove(fixtureNow)
	}
	return c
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

type copyPictures struct{ storedFiles }

func (copyPictures) RowURLs(_ context.Context, _ kernel.OwnerID, rows [][]media.FileRef) ([]string, error) {
	urls := make([]string, len(rows))
	for i, refs := range rows {
		urls[i] = refs[0].SHA256
	}
	return urls, nil
}

func testLibraryDrawingCopy(t *testing.T, s Store) {
	c := sharedCopy(sharedCopySpec{id: "c_plan", title: "Plan", at: fixtureNow})
	c.Content.Kind = librarydomain.KindDrawing
	c.Content.Post.Attachments = []library.AttachmentView{{File: &media.FileRef{Name: "plan.png", Type: media.TypePNG, SHA256: "picture"}}}
	must(t, s.Sharing().CreateCopy(ctx, c))
	must(t, s.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, owner, sharingdomain.Accept, false, fixtureNow)))
	svc := library.NewService(library.Deps{Store: s.Library(), Publisher: eventlog.NewBus(0), Files: copyPictures{}, Clock: kernel.NewFakeClock(fixtureNow)})
	for _, q := range []string{"", "plan"} {
		page, err := svc.Library(ctx, owner, library.Query{Q: q})
		must(t, err)
		if len(page.Items) != 1 || page.Items[0].ThumbURL != "picture" {
			t.Fatalf("want the drawing copy's picture, got %+v", page.Items)
		}
	}
}
