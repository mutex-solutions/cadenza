package storetest

// Reading older artifacts for search while the server runs: it goes on where
// it stopped, and what changes meanwhile is right at every moment.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

var errStopped = errors.New("the server stopped")

func catchUp(t *testing.T, s Store) {
	t.Helper()
	must(t, s.SearchFill().CatchUp(ctx, slog.New(slog.DiscardHandler)))
}

// fillWorld is a store whose artifacts "Old 0" (the oldest) to "Old 3" search
// has not read.
type fillWorld struct {
	t   *testing.T
	s   Store
	p   *sqlstore.Pools
	d   sqlstore.Dialect
	old []*content
}

func newFillWorld(t *testing.T, s Store, p *sqlstore.Pools, d sqlstore.Dialect) *fillWorld {
	w := &fillWorld{t: t, s: s, p: p, d: d}
	for i := range 4 {
		c := newContent(t, s, owner, fmt.Sprintf("Old %d", i))
		c.version("harbour", fmt.Sprintf(`{"body": "lighthouse number%d"}`, i))
		c.question("which quay?")
		w.exec(`UPDATE threads SET updated_at = ` + fmt.Sprint(1000+i) + ` WHERE id = '` + c.th.ID + `'`)
		w.old = append(w.old, c)
	}
	w.forget()
	return w
}

func (w *fillWorld) exec(stmt string) {
	w.t.Helper()
	_, err := w.p.ExecContext(ctx, stmt)
	must(w.t, err)
}

// forget empties the index, as the upgrade leaves it.
func (w *fillWorld) forget() {
	w.t.Helper()
	w.exec(`DELETE FROM search_parts`)
	w.exec(`DELETE FROM search_read`)
	if w.d == sqlstore.SQLite {
		w.exec(`INSERT INTO threads_search (threads_search) VALUES ('delete-all')`)
		w.exec(`INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs`)
	}
}

// fill reads one artifact per transaction and calls before with the number
// of each, from 0; its error stops the fill there.
func (w *fillWorld) fill(before func(n int) error) error {
	n := 0
	f := sqlstore.NewSearchFill(w.d, 0, w.p, func(ctx context.Context, fn func(*sql.Tx) error) error {
		if err := before(n); err != nil {
			return err
		}
		n++
		tx, done, err := w.p.Begin(ctx)
		if err != nil {
			return err
		}
		defer done()
		if err := fn(tx); err != nil {
			return errors.Join(err, tx.Rollback())
		}
		return tx.Commit()
	})
	return f.CatchUp(ctx, slog.New(slog.DiscardHandler))
}

func (w *fillWorld) stopAfter(n int) {
	w.t.Helper()
	if err := w.fill(func(i int) error {
		if i == n {
			return errStopped
		}
		return nil
	}); !errors.Is(err, errStopped) {
		w.t.Fatalf("the fill ended with %v, want it stopped", err)
	}
}

// titles are the artifacts a search finds, in order of their titles.
func (w *fillWorld) titles(q string) string {
	w.t.Helper()
	var out []string
	for title := range places(w.t, w.s, owner, q) {
		out = append(out, title)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func (w *fillWorld) finds(when, q, want string) {
	w.t.Helper()
	if got := w.titles(q); got != want {
		w.t.Errorf("%s: %q finds %q, want %q", when, q, got, want)
	}
}

// asBuiltAgain checks the index holds what building it anew gives.
func (w *fillWorld) asBuiltAgain() {
	w.t.Helper()
	have := indexRows(w.t, w.p, w.d)
	w.forget()
	must(w.t, w.fill(func(int) error { return nil }))
	if want := indexRows(w.t, w.p, w.d); len(want) == 0 || !slices.Equal(have, want) {
		w.t.Errorf("the index\n %s\nis not what building it again gives\n %s", strings.Join(have, "\n "), strings.Join(want, "\n "))
	}
}

// SearchFill runs the fill's tests on stores open makes, with their pools.
func SearchFill(t *testing.T, open func(t *testing.T) (Store, *sqlstore.Pools, sqlstore.Dialect)) {
	for name, test := range map[string]func(*testing.T, *fillWorld){
		"StopsAndGoesOn": fillStopsAndGoesOn, "Changed": fillChanged, "Deleted": fillDeleted, "Hidden": fillHidden,
		"TwoServers": fillTwoServers, "SaysSo": fillSaysSo, "WokenWhileLooking": fillWoken, "OneFails": fillOneFails,
	} {
		t.Run(name, func(t *testing.T) {
			s, p, d := open(t)
			test(t, newFillWorld(t, s, p, d))
		})
	}
}

func fillStopsAndGoesOn(_ *testing.T, w *fillWorld) {
	w.finds("before", "lighthouse", "")
	w.finds("before", "old", "Old 0, Old 1, Old 2, Old 3")
	w.stopAfter(2)
	w.finds("stopped", "lighthouse", "Old 2, Old 3")
	w.finds("stopped", "old", "Old 0, Old 1, Old 2, Old 3")
	taken := 0
	must(w.t, w.fill(func(int) error { taken++; return nil }))
	if taken != 2 {
		w.t.Errorf("after the restart it read %d artifacts, want the 2 left", taken)
	}
	w.finds("done", "lighthouse", "Old 0, Old 1, Old 2, Old 3")
	w.asBuiltAgain()
}

// An artifact that changes before its turn is found at once, whole; one that
// changes after it, and a new one, too.
func fillChanged(_ *testing.T, w *fillWorld) {
	w.stopAfter(1)
	w.old[0].reply(librarydomain.ReplyNote, "", "tide")
	w.finds("a reply to one not read", "tide", "Old 0")
	w.finds("a reply to one not read", "number0", "Old 0")
	w.old[1].question("which buoy?")
	w.finds("a question on one not read", "buoy", "Old 1")
	w.finds("a question on one not read", "number1", "Old 1")
	rep := w.old[3].reply(librarydomain.ReplyNote, "", "pilot")
	must(w.t, w.s.Library().SetAgentReply(ctx, owner, rep, "berth", t0))
	w.finds("one read before", "berth", "Old 3")
	newContent(w.t, w.s, owner, "New").version("lighthouse", `{}`)
	w.finds("a new one", "lighthouse", "New, Old 0, Old 1, Old 3")
	// The last one gets a new version between the list and its turn.
	must(w.t, w.fill(func(int) error { w.old[2].version("dredger", `{}`); return nil }))
	w.finds("done", "dredger", "Old 2")
	w.finds("done", "number2", "")
	w.finds("done", "quay", "Old 0, Old 1, Old 2, Old 3")
	w.asBuiltAgain()
}

// An artifact deleted before its turn stays out, and is whole after an undo.
func fillDeleted(_ *testing.T, w *fillWorld) {
	lib := libraryOver(w.s.Library())
	must(w.t, w.fill(func(n int) error {
		switch n {
		case 0:
			return lib.Delete(ctx, owner, w.old[1].th.ID) // not read yet
		case 2:
			return lib.Delete(ctx, owner, w.old[3].th.ID) // read already
		}
		return nil
	}))
	w.finds("two deleted", "lighthouse", "Old 0, Old 2")
	for _, r := range indexRows(w.t, w.p, w.d) {
		if strings.Contains(r, "number1") || strings.Contains(r, "number3") {
			w.t.Errorf("a deleted artifact is in the index: %s", r)
		}
	}
	must(w.t, lib.Restore(ctx, owner, w.old[1].th.ID))
	w.finds("undone", "lighthouse", "Old 0, Old 1, Old 2")
	w.asBuiltAgain()
}

// Archiving before its turn keeps an artifact out of a search, and the text
// of a copy others sent is never read, taken down or not.
func fillHidden(t *testing.T, w *fillWorld) {
	c := sharedCopy(sharedCopySpec{id: "c_sent", title: "Sent plan", at: fixtureNow})
	c.Content.Summary, c.Content.Post.Summary = "lighthouse", "lighthouse"
	must(t, w.s.Sharing().CreateCopy(ctx, c))
	must(t, w.s.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, owner, sharingdomain.Accept, false, fixtureNow)))
	must(t, w.fill(func(n int) error {
		if n > 0 {
			return nil
		}
		return libraryOver(w.s.Library()).SetThreadStatus(ctx, owner, w.old[0].th.ID, library.ThreadStatusInput{Status: librarydomain.ThreadArchived})
	}))
	w.finds("archived before its turn", "lighthouse", "Old 1, Old 2, Old 3")
	rows, err := w.s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: library.Filter{Words: []string{"lighthouse"}, Archived: true}, Limit: 9})
	must(t, err)
	if len(rows) != 4 {
		t.Errorf("with archived ones the search finds %d, want 4", len(rows))
	}
}

// Two servers fill at the same moment, as when one replaces the other.
func fillTwoServers(t *testing.T, w *fillWorld) {
	for i := range 30 {
		newContent(t, w.s, owner, fmt.Sprintf("More %d", i)).version("breakwater", `{"body": "gull"}`)
	}
	w.forget()
	var both sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		both.Go(func() { errs[i] = w.fill(func(int) error { return nil }) })
	}
	both.Wait()
	must(t, errors.Join(errs...))
	w.asBuiltAgain()
}

// fillsAfterPage ends the fill once the rows of a page are read.
type fillsAfterPage struct {
	library.Store
	fill func()
}

func (s fillsAfterPage) LibraryPage(ctx context.Context, who kernel.OwnerID, q library.PageQuery) ([]library.PageRow, error) {
	rows, err := s.Store.LibraryPage(ctx, who, q)
	s.fill()
	return rows, err
}

// A search says it may miss text only to the owner whose artifacts wait, and
// only until they are read.
func fillSaysSo(t *testing.T, w *fillWorld) {
	lib := libraryOver(w.s.Library())
	says := func(who kernel.OwnerID, q library.Query) bool {
		t.Helper()
		p, err := lib.Library(ctx, who, q)
		must(t, err)
		return p.StillReading
	}
	search := library.Query{Q: "lighthouse"}
	if !says(owner, search) {
		t.Error("the search doesn't say that artifacts are still to be read")
	}
	if says(owner, library.Query{}) {
		t.Error("the library without a search says it")
	}
	if says("o_none", search) {
		t.Error("an account with nothing to read is told it")
	}
	// The fill ends right after the rows were read: they still miss text.
	p, err := libraryOver(fillsAfterPage{w.s.Library(), func() { catchUp(t, w.s) }}).Library(ctx, owner, search)
	must(t, err)
	if len(p.Items) != 0 || !p.StillReading {
		t.Errorf("a page read before the end of the fill has %d rows and says %v", len(p.Items), p.StillReading)
	}
	if says(owner, search) {
		t.Error("it still says so when all is read")
	}
	w.finds("read", "lighthouse", "Old 0, Old 1, Old 2, Old 3")
}

// An import that ends while the fill finds nothing left is not missed: Run
// goes on after it.
func fillWoken(t *testing.T, w *fillWorld) {
	run, stop := context.WithCancel(ctx)
	ended := make(chan struct{})
	go func() { defer close(ended); w.s.SearchFill().Run(run, slog.New(slog.DiscardHandler)) }()
	defer func() { stop(); <-ended }()
	read := func() {
		t.Helper()
		deadline := time.After(time.Minute)
		for {
			behind, err := w.s.Library().SearchBehind(ctx, owner)
			must(t, err)
			if !behind {
				return
			}
			select {
			case <-deadline:
				t.Fatal("the artifacts were not read")
			case <-time.After(time.Millisecond):
			}
		}
	}
	read()
	w.finds("the first run", "lighthouse", "Old 0, Old 1, Old 2, Old 3")
	w.forget()
	w.s.SearchFill().Wake()
	read()
	w.finds("woken", "lighthouse", "Old 0, Old 1, Old 2, Old 3")
}

// An artifact that can't be read doesn't keep the others from their turn, and
// no search says forever that it is still to come.
func fillOneFails(t *testing.T, w *fillWorld) {
	bad := w.old[3].th.ID
	f := sqlstore.NewSearchFill(w.d, 0, w.p, func(ctx context.Context, fn func(*sql.Tx) error) error {
		tx, done, err := w.p.Begin(ctx)
		if err != nil {
			return err
		}
		defer done()
		if err := fn(tx); err != nil {
			return errors.Join(err, tx.Rollback())
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM search_read WHERE thread_id = '`+bad+`'`).Scan(&n); err != nil || n > 0 {
			return errors.Join(errStopped, err, tx.Rollback())
		}
		return tx.Commit()
	})
	log := slog.New(slog.DiscardHandler)
	for range 3 {
		if err := f.CatchUp(ctx, log); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), bad) {
			t.Fatalf("the error doesn't name the artifact: %v", err)
		}
	}
	must(t, f.CatchUp(ctx, log))
	w.finds("without the one that fails", "lighthouse", "Old 0, Old 1, Old 2")
	if behind, err := f.Behind(ctx, owner); err != nil || behind {
		t.Errorf("it is behind forever: %v %v", behind, err)
	}
	must(t, w.fill(func(int) error { return nil }))
	w.finds("after a restart", "lighthouse", "Old 0, Old 1, Old 2, Old 3")
}
