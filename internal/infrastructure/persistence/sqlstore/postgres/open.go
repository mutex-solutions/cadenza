// Package postgres is Cadenza's Postgres storage, for real use.
package postgres

import (
	"context"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres/db"
)

// Open connects to Postgres at url (postgres://…) and applies the schema.
func Open(ctx context.Context, url string) (*Store, error) {
	return OpenWrapped(ctx, url, nil)
}

// OpenWrapped is Open with the database driver wrapped by wrap (benchmarks
// count queries this way). A nil wrap is the plain driver.
func OpenWrapped(ctx context.Context, url string, wrap sqlstore.DriverWrapper) (*Store, error) {
	sdb, err := sqlstore.OpenDB("pgx", url, wrap)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	sdb.SetMaxOpenConns(16)
	sdb.SetMaxIdleConns(4)
	if err := sdb.PingContext(ctx); err != nil {
		sdb.Close()
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := sqlstore.Migrate(ctx, sdb, "postgres"); err != nil {
		sdb.Close()
		return nil, err
	}
	pools := sqlstore.SharedPool(sdb)
	return &Store{p: pools, q: db.New(pools)}, nil
}
