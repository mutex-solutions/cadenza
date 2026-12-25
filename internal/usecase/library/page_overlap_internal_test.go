package library

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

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
		if err != nil || page.Counts == nil || page.Counts.Total != 3 {
			t.Fatalf("got %+v, %v", page.Counts, err)
		}
	})
}
