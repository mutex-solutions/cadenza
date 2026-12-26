package harness

import (
	"context"
	"fmt"
	"net/url"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The scrolling calls start after each of the first scrollPages pages of
// scrollStep rows.
const (
	scrollPages = 10
	scrollStep  = 10
)

// librarySearches are what the owner types into the search box: title
// words, a prefix, two words, an agent and a machine. Each one finds rows in
// the small library of the query-growth check as in the large one: a search
// that finds nothing skips reading the rows' facts, two statements fewer,
// which would read as queries growing with the library.
var librarySearches = []string{"checkout", "migr", "fix login", "claude", dataset.MachineName(searchedMachine), "search index"}

// contentSearches are words found only inside artifacts: in every summary,
// in the text of some templates, in answers and comments, and a title word
// with a content word.
var contentSearches = []string{"tests pass", "empty state", "spacing mobile", "approach", "properly", "refactor tests"}

// searchedMachine is the machine searched for: every library has at least
// two (dataset.Shape.Scaled).
const searchedMachine = 1

// libraryActions are the owner's library in pages. They stay out of the
// background mix (rate 0) while the web app loads the whole list through
// "library".
func libraryActions() []Action {
	return []Action{
		// The first page: 50 rows and every count, as the library opens.
		{Name: "library-page", Endpoint: "library", Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/library", Token: w.owner}
		}},
		// Scrolling: later pages by cursor, one read each.
		{Name: "library-scroll", Endpoint: "library", Setup: libraryCursors, Call: func(w *World, i int) Call {
			return Call{Method: "GET", Path: "/api/v1/library?cursor=" + w.queue[i%len(w.queue)], Token: w.owner}
		}},
		// The filter line: Needs you on one machine, or what agents made that you approved.
		{Name: "library-filter", Endpoint: "library", Setup: machineIDs, Call: func(w *World, i int) Call {
			if i%2 == 0 {
				return Call{Method: "GET", Path: "/api/v1/library?need=1&machine=" + w.queue[i%len(w.queue)], Token: w.owner}
			}
			return Call{Method: "GET", Path: "/api/v1/library?who=agents&also=approved", Token: w.owner}
		}},
		{Name: "library-search", Endpoint: "library", Call: func(w *World, i int) Call {
			q := url.Values{"q": {librarySearches[i%len(librarySearches)]}}
			return Call{Method: "GET", Path: "/api/v1/library?" + q.Encode(), Token: w.owner}
		}},
		{Name: "library-search-text", Endpoint: "library", Call: func(w *World, i int) Call {
			q := url.Values{"q": {contentSearches[i%len(contentSearches)]}}
			return Call{Method: "GET", Path: "/api/v1/library?" + q.Encode(), Token: w.owner}
		}},
		// Starring runs before unstarring (actions run by name), so each
		// unstar removes a star the star calls added.
		{Name: "star", Endpoint: "star", Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/api/v1/artifacts/" + w.thread(i).ID + "/star", Token: w.owner}
		}},
		{Name: "unstar", Endpoint: "unstar", Call: func(w *World, i int) Call {
			return Call{Method: "DELETE", Path: "/api/v1/artifacts/" + w.thread(i).ID + "/star", Token: w.owner}
		}},
	}
}

// libraryCursors walks the first pages of the library and keeps their
// cursors for the scrolling calls. The walk takes small pages so even the
// small libraries of the query-growth check have several; a cursor's cost
// does not depend on how deep it is (the index seeks to it).
func libraryCursors(ctx context.Context, w *World, _ int) error {
	w.queue = w.queue[:0]
	path := "/api/v1/library?limit=" + fmt.Sprint(scrollStep)
	for range scrollPages {
		var page spec.LibraryPage
		if _, err := w.c.Do(ctx, Call{Method: "GET", Path: path, Token: w.owner}, &page); err != nil {
			return err
		}
		if page.Next == "" {
			break
		}
		w.queue = append(w.queue, page.Next)
		path = "/api/v1/library?limit=" + fmt.Sprint(scrollStep) + "&cursor=" + page.Next
	}
	if len(w.queue) == 0 {
		return fmt.Errorf("the library has a single page: nothing to scroll")
	}
	return nil
}
