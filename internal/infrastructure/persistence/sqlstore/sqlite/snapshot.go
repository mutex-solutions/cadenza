package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// Snapshot copies the database file at path into dst (which must not
// exist) with VACUUM INTO, and returns the copy's schema version and the
// distinct SHA-256 hashes its files table references. VACUUM INTO reads
// inside one transaction, so the copy is consistent even while a server
// writes; it takes no writer claim and changes nothing, not even the schema
// of an older database. A database a later version updated is refused before
// it is copied.
func Snapshot(ctx context.Context, path, dst string, fingerprint ...*string) (int64, []string, error) {
	return snapshot(ctx, path, dst, nil, fingerprint...)
}

func snapshot(ctx context.Context, path, dst string, afterCheck func(), fingerprint ...*string) (int64, []string, error) {
	if err := checkRestoreFinished(path); err != nil {
		return 0, nil, err
	}
	if afterCheck != nil {
		afterCheck()
	}
	if _, err := os.Stat(path); err != nil {
		return 0, nil, fmt.Errorf("open the database: %w", err)
	}
	db, err := sql.Open("sqlite", fileURI(path, "_pragma=busy_timeout(5000)"))
	if err != nil {
		return 0, nil, fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()
	if v, err := sqlstore.SchemaVersion(ctx, db); err != nil {
		return 0, nil, err
	} else if err := sqlstore.RefuseLater("sqlite", v); err != nil {
		return 0, nil, err
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		return 0, nil, fmt.Errorf("copy the database: %w", err)
	}
	// A restore may have replaced the database between the first check
	// and opening it. Check the source again before accepting the copy.
	if err := checkRestoreFinished(path); err != nil {
		return 0, nil, err
	}
	return checkedCopy(ctx, dst, fingerprint...)
}
