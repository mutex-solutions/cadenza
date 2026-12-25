package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// ReadFileTraces reads what the database file at path knows about stored
// files, at one moment. It opens the file read-only, takes no writer claim
// and changes nothing, so it can run while a server writes.
func ReadFileTraces(ctx context.Context, path string, also []string) (files.Traces, error) {
	if _, err := os.Stat(path); err != nil {
		return files.Traces{}, fmt.Errorf("open the database: %w", err)
	}
	db, err := sql.Open("sqlite", readOnlyURI(path))
	if err != nil {
		return files.Traces{}, fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()
	return sqlstore.SnapshotFileTraces(ctx, db, dialect, "sqlite", also)
}

func readOnlyURI(path string) string {
	return fileURI(path, "mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)")
}
