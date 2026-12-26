package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// ReadOpen reads which links and accounts are open in the database file at
// path, of any schema version. It takes no writer claim and changes nothing.
func ReadOpen(ctx context.Context, path string, limits []sqlstore.OpenShare) (sqlstore.OpenThings, error) {
	if _, err := os.Stat(path); err != nil {
		return sqlstore.OpenThings{}, fmt.Errorf("open the database: %w", err)
	}
	db, err := sql.Open("sqlite", readOnlyURI(path))
	if err != nil {
		return sqlstore.OpenThings{}, fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()
	return sqlstore.ReadOpen(ctx, db, dialect, limits)
}

// CloseOpen closes what pick chooses (sqlstore.CloseOpen) in the database file
// at path, without migrating it. It fails with OtherWriterError while a server
// uses the file.
func CloseOpen(ctx context.Context, path string, at time.Time, limits []sqlstore.OpenShare, pick func(sqlstore.OpenThings) (sqlstore.OpenThings, error)) (err error) {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	lock, err := lockDatabaseFile(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()
	db, err := sql.Open("sqlite", fileURI(path, "_pragma=busy_timeout(5000)&_txlock=immediate"))
	if err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	return sqlstore.CloseOpen(ctx, db, dialect, at, limits, pick)
}
