package storetest

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// most is how many arguments one statement may have on each engine.
var most = map[sqlstore.Dialect]int{sqlstore.SQLite: 32766, sqlstore.Postgres: 65535}

// SearchWithManyNames searches with eight words that each match as many of the
// owner's repos as one page statement can name on the engine: the counts of
// that search are read too, with no more arguments than the page.
func SearchWithManyNames(t *testing.T, s Store, d sqlstore.Dialect) {
	const owner = "o"
	search := func(repos int) library.Filter {
		f := library.Filter{Words: []string{"a", "b", "c", "d", "e", "f", "g", "h"}, Now: 1}
		names := make([]string, repos)
		for i := range names {
			names[i] = fmt.Sprintf("abcdefgh-%d", i)
		}
		for range f.Words {
			f.Places = append(f.Places, librarydomain.PlaceMatch{Repos: names})
		}
		return f
	}
	arguments := func(f library.Filter) int {
		_, args := sqlstore.LibraryPageSQL(d, owner, library.PageQuery{Filter: f, Limit: 51})
		return len(args)
	}
	repos := most[d] / 8
	for arguments(search(repos)) > most[d] {
		repos--
	}
	f := search(repos)
	if _, counted := sqlstore.LibraryCountsSQL(d, owner, f); len(counted) > arguments(f) {
		t.Errorf("the counts have %d arguments, the page %d: a search that shows a page could fail to count", len(counted), arguments(f))
	}
	if _, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: f, Limit: 51}); err != nil {
		t.Fatalf("page of a search that names %d repos in each of 8 words (%d arguments): %v", repos, arguments(f), err)
	}
	if _, err := s.Library().LibraryCounts(ctx, owner, f); err != nil {
		t.Errorf("counts of the search whose page was read: %v", err)
	}
	if _, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: search(repos + 1), Limit: 51}); err == nil {
		t.Errorf("a page with %d arguments was read: the limit of %d is no longer the engine's", arguments(search(repos+1)), most[d])
	}
}
