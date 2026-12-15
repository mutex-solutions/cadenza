package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Pages reads the owner's library a page at a time (ADR-0010). The page and
// the counts apply the same filter, but they are separate statements outside
// any transaction: a write between them can make them differ by that write
// (a count one off the rows shown). The events after the page's as_of carry
// that write, so the client's view settles; no lock is held for it.
type Pages interface {
	// LibraryPage returns up to q.Limit rows after q.After that match
	// q.Filter, newest change first (updated_at, then id, both descending).
	LibraryPage(ctx context.Context, owner kernel.OwnerID, q PageQuery) ([]PageRow, error)
	// LibraryCounts counts the library per machine and author, with and
	// without the filter, in one read.
	LibraryCounts(ctx context.Context, owner kernel.OwnerID, f Filter) ([]CountRow, error)
	// LibraryPlaces lists the owner's machines, agents and repos.
	LibraryPlaces(ctx context.Context, owner kernel.OwnerID) (librarydomain.Places, error)
}

// Stars are the owner's marks on artifacts (R83).
type Stars interface {
	// AddStar stars an artifact; false when it was starred already.
	AddStar(ctx context.Context, owner kernel.OwnerID, artifactID string, at time.Time) (bool, error)
	// RemoveStar removes a star; false when there was none.
	RemoveStar(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error)
}
