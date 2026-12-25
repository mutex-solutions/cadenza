package library_test

// What counts as the owner seeing what an agent archived, and what retention
// deletes because of it.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// rowsSeen is what an app reports once these rows of Archived were on screen.
func (f *fixture) rowsSeen(t *testing.T, ids ...string) (seen []library.SeenArchive) {
	t.Helper()
	for _, it := range f.page(t, library.Query{Also: librarydomain.AlsoArchived}).Items {
		if slices.Contains(ids, it.ID) {
			seen = append(seen, library.SeenArchive{ID: it.ID, ArchivedAt: kernel.FromMillis(it.ArchivedBy.At)})
		}
	}
	if len(seen) != len(ids) {
		t.Fatalf("rows %+v for %v", seen, ids)
	}
	return seen
}

func (f *fixture) keepArchived(t *testing.T, days int) {
	t.Helper()
	_, err := f.Library.SetRetention(ctx, f.owner, days)
	must(t, err)
}

// Retention counts from when the owner saw the row in Archived, and never
// deletes one they haven't seen.
func TestRetentionWaitsUntilTheOwnerSawIt(t *testing.T) {
	f := setup(t)
	f.keepArchived(t, 30)
	unseen, seen, owners := f.post(t, "Unseen"), f.post(t, "Seen"), f.post(t, "Owner's")
	for _, id := range []string{unseen, seen} {
		must(t, f.Library.Archive(ctx, f.a, id))
	}
	f.setStatus(t, owners, librarydomain.ThreadArchived)
	expect := func(when string, expired int, gone ...string) {
		t.Helper()
		if res := f.sweep(t); res.Expired != expired {
			t.Fatalf("%s: expired %d, want %d", when, res.Expired, expired)
		}
		for _, id := range gone {
			if _, err := f.Library.ThreadView(ctx, f.owner, id); !kernel.Is(err, kernel.KindNotFound) {
				t.Fatalf("%s: %s is still there: %v", when, id, err)
			}
		}
	}
	f.Clock.Advance(31 * day)
	expect("before anything was seen", 1, owners)
	row := f.rowsSeen(t, seen)
	must(t, f.Library.SeeArchived(ctx, f.owner, row))
	f.Clock.Advance(29 * day)
	// Seeing it again doesn't start the days again.
	must(t, f.Library.SeeArchived(ctx, f.owner, row))
	expect("29 days after it was seen", 0)
	f.Clock.Advance(2 * day)
	expect("31 days after it was seen", 1, seen)
	f.Clock.Advance(400 * day)
	expect("a year later, still not seen", 0)
	if !f.archived(t, unseen) {
		t.Fatal("the unseen one is gone")
	}
}

// Opening an artifact by its link, or its page being open when an agent
// archives it, isn't seeing it in Archived.
func TestOpeningTheArtifactIsNotSeeingItInArchived(t *testing.T) {
	f := setup(t)
	f.keepArchived(t, 30)
	id := f.post(t, "Work")
	must(t, f.Library.Archive(ctx, f.a, id))
	must(t, f.Library.MarkRead(ctx, f.owner, id))
	f.Clock.Advance(31 * day)
	if res := f.sweep(t); res.Expired != 0 {
		t.Fatal("deleted although its row in Archived was never seen")
	}
}

// A device's word that arrives late is about the archiving it showed, not
// about a later one.
func TestSeeingAnEarlierArchivingDoesNotCountForALaterOne(t *testing.T) {
	f := setup(t)
	f.keepArchived(t, 30)
	id := f.post(t, "Work")
	must(t, f.Library.Archive(ctx, f.a, id))
	late := f.rowsSeen(t, id)
	f.setStatus(t, id, librarydomain.ThreadActive)
	f.Clock.Advance(time.Minute)
	must(t, f.Library.Archive(ctx, f.a, id))
	must(t, f.Library.SeeArchived(ctx, f.owner, late))
	f.Clock.Advance(31 * day)
	if res := f.sweep(t); res.Expired != 0 {
		t.Fatal("the late word about the first archiving let the second be deleted")
	}
}

// duringSweep runs then right after the sweep listed what to delete.
type duringSweep struct {
	library.Store
	then func()
}

func (s duringSweep) ArchivedBefore(ctx context.Context, owner kernel.OwnerID, before time.Time, limit int) ([]string, error) {
	ids, err := s.Store.ArchivedBefore(ctx, owner, before, limit)
	s.then()
	return ids, err
}

// Brought back and archived again while a sweep runs, its days start anew,
// whoever archived it.
func TestSweepKeepsWhatWasArchivedAgainMeanwhile(t *testing.T) {
	for name, again := range map[string]func(*fixture, *testing.T, string){
		"by the owner": func(f *fixture, t *testing.T, id string) { f.setStatus(t, id, librarydomain.ThreadArchived) },
		"by the agent": func(f *fixture, t *testing.T, id string) { must(t, f.Library.Archive(ctx, f.a, id)) },
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.keepArchived(t, 30)
			id := f.post(t, "Work")
			must(t, f.Library.Archive(ctx, f.a, id))
			must(t, f.Library.SeeArchived(ctx, f.owner, f.rowsSeen(t, id)))
			f.Clock.Advance(31 * day)
			lib := f.libraryOn(duringSweep{f.Store.Library(), func() {
				f.setStatus(t, id, librarydomain.ThreadActive)
				again(f, t, id)
			}})
			res, err := lib.Sweep(ctx)
			must(t, err)
			if !f.archived(t, id) || res.Expired != 0 {
				t.Fatalf("expired %d, want it kept", res.Expired)
			}
		})
	}
}

// libraryOn is the library service on another store.
func (f *fixture) libraryOn(s library.Store) *library.Service {
	return library.NewService(library.Deps{
		Store: s, Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus,
		Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL,
	})
}

// seenOrder notes in which order a call marks rows, which is the order it
// locks them in.
type seenOrder struct {
	library.Store
	ids *[]string
}

func (s seenOrder) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(seenOrderRepo{r, s.ids}) })
}

type seenOrderRepo struct {
	library.Repo
	ids *[]string
}

func (r seenOrderRepo) SeeAgentArchive(ctx context.Context, owner kernel.OwnerID, row library.SeenArchive, at time.Time) error {
	*r.ids = append(*r.ids, row.ID)
	return r.Repo.SeeAgentArchive(ctx, owner, row, at)
}

// Two devices that show the same rows in another order must not wait for
// each other's locks for ever: every call takes them in one order.
func TestSeenRowsAreLockedInOneOrder(t *testing.T) {
	f := setup(t)
	a, b := library.SeenArchive{ID: "t_a"}, library.SeenArchive{ID: "t_b"}
	for _, shown := range [][]library.SeenArchive{{b, a, b}, {a, b}} {
		var got []string
		must(t, f.libraryOn(seenOrder{f.Store.Library(), &got}).SeeArchived(ctx, f.owner, shown))
		if want := []string{"t_a", "t_b"}; !slices.Equal(got, want) {
			t.Errorf("shown %v: locked %v, want %v", shown, got, want)
		}
	}
}

func TestSeeArchivedTakesAFewRows(t *testing.T) {
	f := setup(t)
	for _, rows := range [][]library.SeenArchive{nil, make([]library.SeenArchive, 201)} {
		if err := f.Library.SeeArchived(ctx, f.owner, rows); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%d rows: %v", len(rows), err)
		}
	}
}
