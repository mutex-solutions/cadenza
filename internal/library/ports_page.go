package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Pages reads the owner's library a page at a time (ADR-0010). Both reads
// run outside transactions and apply the same filter, so a page's rows and
// the counts agree.
type Pages interface {
	// LibraryPage returns up to q.Limit rows after q.After that match
	// q.Filter, newest change first (updated_at, then id, both descending).
	LibraryPage(ctx context.Context, owner kernel.OwnerID, q PageQuery) ([]PageRow, error)
	// LibraryCounts counts the library per machine and author, with and
	// without the filter, in one read.
	LibraryCounts(ctx context.Context, owner kernel.OwnerID, f Filter) ([]CountRow, error)
	// LibraryPlaces lists the owner's machines, agents and repos.
	LibraryPlaces(ctx context.Context, owner kernel.OwnerID) (Places, error)
}

// Stars are the owner's marks on artifacts (R83).
type Stars interface {
	// AddStar stars an artifact; false when it was starred already.
	AddStar(ctx context.Context, owner kernel.OwnerID, artifactID string, at time.Time) (bool, error)
	// RemoveStar removes a star; false when there was none.
	RemoveStar(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error)
}
