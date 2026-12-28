package library

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// besideStore reads a page only once the counts have begun.
type besideStore struct {
	Store
	counting chan struct{}
}

func (s besideStore) LibraryCounts(context.Context, kernel.OwnerID, Filter) ([]CountRow, error) {
	close(s.counting)
	return []CountRow{{Author: "agent", Total: 3, Matching: 3}}, nil
}

func (besideStore) LibraryAgents(context.Context, kernel.OwnerID) ([]string, error) {
	return []string{"codex"}, nil
}

func (s besideStore) LibraryPage(context.Context, kernel.OwnerID, PageQuery) ([]PageRow, error) {
	<-s.counting
	return nil, nil
}

type releasedAt struct{ Publisher }

func (releasedAt) Released() int64 { return 0 }

// The first page counts the library while its rows are read, not after: here
// the rows come only once the counts have begun, so reading one after the
// other would never end.
func TestFirstPageCountsWhileItsRowsAreRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &Service{store: besideStore{counting: make(chan struct{})}, clock: kernel.NewFakeClock(time.Unix(1, 0)), pub: releasedAt{}}
		done := make(chan struct{})
		var page Page
		var err error
		go func() {
			defer close(done)
			page, err = s.Library(t.Context(), "o", Query{})
		}()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("the rows waited for the counts to begin, and the counts were not begun beside them")
		}
		if err != nil || page.Counts == nil || page.Counts.Total != 3 || len(page.Counts.Agents) != 1 {
			t.Fatalf("got %+v, %v", page.Counts, err)
		}
	})
}

// factsStore reads what the rows say only once it is read where the words are.
type factsStore struct {
	Store
	finding chan struct{}
}

func (factsStore) LibraryPlaces(context.Context, kernel.OwnerID) (librarydomain.Places, error) {
	return librarydomain.Places{}, nil
}

func (factsStore) SearchBehind(context.Context, kernel.OwnerID) (bool, error) { return false, nil }

func (factsStore) LibraryCounts(context.Context, kernel.OwnerID, Filter) ([]CountRow, error) {
	return nil, nil
}

func (factsStore) LibraryAgents(context.Context, kernel.OwnerID) ([]string, error) { return nil, nil }

func (factsStore) LibraryPage(context.Context, kernel.OwnerID, PageQuery) ([]PageRow, error) {
	return []PageRow{{ThreadRow: ThreadRow{Thread: Thread{ID: "t"}}}}, nil
}

func (s factsStore) LibraryFound(context.Context, kernel.OwnerID, []string, []string, ...OriginalKey) (map[string][]FoundPart, error) {
	close(s.finding)
	return map[string][]FoundPart{"t": {{Kind: librarydomain.FoundText, Matches: []bool{true}}}}, nil
}

func (s factsStore) LibraryRowFacts(context.Context, kernel.OwnerID, []string, time.Time, ...OriginalKey) (map[string]RowFacts, error) {
	<-s.finding
	return map[string]RowFacts{}, nil
}

// A search reads where the words are while it reads what the rows say.
func TestASearchReadsWhereItsWordsAreBesideItsRows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &Service{store: factsStore{finding: make(chan struct{})}, clock: kernel.NewFakeClock(time.Unix(1, 0)), pub: releasedAt{}}
		done := make(chan struct{})
		var page Page
		var err error
		go func() {
			defer close(done)
			page, err = s.Library(t.Context(), "o", Query{Q: "word"})
		}()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("where the words are was not read beside what the rows say")
		}
		if err != nil || len(page.Items) != 1 || page.Items[0].Found == nil {
			t.Fatalf("got %+v, %v", page.Items, err)
		}
	})
}
