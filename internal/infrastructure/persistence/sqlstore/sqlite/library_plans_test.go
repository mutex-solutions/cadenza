// The first page of the library is asked all the time and counts everything
// the owner has: each of its statements goes through the artifacts, the
// search index and the names once.

package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestLibraryStatementsReadOnce(t *testing.T) {
	s := openMemory(t)
	search := library.Filter{Words: []string{"fix", "login"}}
	named := library.Filter{Words: []string{"fix", "vm"}, Places: []librarydomain.PlaceMatch{{}, {MachineIDs: []string{"m"}}}}
	approved := library.Filter{Who: librarydomain.WhoAgents, Also: []string{librarydomain.AlsoApproved}}
	counts := func(f library.Filter) string {
		q, args := sqlstore.LibraryCountsSQL(dialect, "o", f)
		return planOf(t, s, q, args...)
	}
	page := func(f library.Filter) string {
		q, args := sqlstore.LibraryPageSQL(dialect, "o", library.PageQuery{Filter: f, Limit: 51})
		return planOf(t, s, q, args...)
	}
	received := func(limit int) string {
		q, args := sqlstore.SharedPageSQL(dialect, "o", nil, limit)
		return planOf(t, s, q, args...)
	}
	const (
		allRows     = "SEARCH t USING COVERING INDEX threads_owner_counts (owner_id=?)\n"
		machineRows = "SEARCH t USING COVERING INDEX threads_owner_counts (owner_id=? AND machine_id=?)\n"
		words       = "SCAN threads_search"
		content     = "SCAN search_parts_fts"
		reports     = "LIST SUBQUERY 1\nSEARCH d USING INDEX reports_by_status (status=?)\n"
		twin        = "SEARCH o USING INDEX copy_heads_original (artifact_id=? AND owner_id=?)\n"
	)
	for _, c := range []struct {
		name, plan, step string
		want             int
	}{
		{"the artifacts, for the counts", counts(library.Filter{}), allRows, 1},
		{"the artifacts, for the counts of a search", counts(search), allRows, 1},
		{"the artifacts, for the counts of a filter", counts(approved), allRows, 1},
		{"the artifacts, for the counts of a machine", counts(library.Filter{MachineID: "m"}), allRows, 1},
		{"the artifacts of that machine", counts(library.Filter{MachineID: "m"}), machineRows, 1},
		// A word may be in the title and the other in the content: each is looked up in both.
		{"the titles, for the counts of two words", counts(search), words, 2},
		{"the content, for the counts of two words", counts(search), content, 2},
		{"the titles, for a page of two words", page(search), words, 2},
		{"the content, for a page of two words", page(search), content, 2},
		{"the titles, when a word is a machine's name", page(named), words, 2},
		{"the reports, for the received copies a search reads", received(0), reports, 1},
		{"the reports, for a page of received copies", received(51), reports, 1},
		{"the other copies of an original", received(0), twin, 1},
	} {
		if got := strings.Count(c.plan+"\n", c.step); got != c.want {
			t.Errorf("%s: read %d times, want %d:\n%s", c.name, got, c.want, c.plan)
		}
	}
	places := planOf(t, s, storetest.NamedQuery(t, "librarypage.sql", "LibraryPlaces", "'x'"))
	if got := strings.Count(places, "SCAN ") + strings.Count(places, "SEARCH "); got != 2 {
		t.Errorf("the names a search knows: %d reads, want the machines and the sessions once each:\n%s", got, places)
	}
}
