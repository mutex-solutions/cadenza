package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// ReadHostCopies is sqlstore.ReadHostCopies on the database at path, for
// reading only and beside the running server.
func ReadHostCopies(ctx context.Context, path, here string, since time.Time) ([]sqlstore.HostCopy, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("open the database: %w", err)
	}
	db, err := sql.Open("sqlite", readOnlyURI(path))
	if err != nil {
		return nil, fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()
	return sqlstore.ReadHostCopies(ctx, db, dialect, "sqlite", here, since)
}
