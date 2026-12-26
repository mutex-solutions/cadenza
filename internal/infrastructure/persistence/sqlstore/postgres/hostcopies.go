package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// ReadHostCopies is sqlstore.ReadHostCopies on the database at url, for
// reading only and beside the running server.
func ReadHostCopies(ctx context.Context, url, here string, since time.Time) ([]sqlstore.HostCopy, error) {
	db, err := openDB(url, nil)
	if err != nil {
		return nil, fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()
	return sqlstore.ReadHostCopies(ctx, db, dialect, "postgres", here, since)
}
