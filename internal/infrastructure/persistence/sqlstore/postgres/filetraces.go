package postgres

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// ReadFileTraces reads what the database at url knows about stored files, in
// one repeatable-read, read-only transaction. It takes no writer claim and
// changes nothing, so it can run while a server writes.
func ReadFileTraces(ctx context.Context, url string, also []string) (files.Traces, error) {
	db, err := openDB(url, nil)
	if err != nil {
		return files.Traces{}, fmt.Errorf("open postgres: %w", err)
	}
	defer db.Close()
	return sqlstore.SnapshotFileTraces(ctx, db, dialect, "postgres", also)
}
