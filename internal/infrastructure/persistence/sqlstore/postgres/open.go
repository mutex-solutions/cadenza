package postgres

import (
	"context"
	"errors"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres/db"
)

// Open connects to Postgres at url, takes the writer lock and applies the
// schema. A second server on the same database is refused before any
// migration runs.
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
	pools := sqlstore.SharedPool(sdb)
	fence := newOpenWriterFence()
	s := &Store{p: pools, q: db.New(pools), writerFence: fence}
	conn, err := s.takeWriterConn(ctx)
	if err != nil {
		return nil, errors.Join(err, pools.Close())
	}
	fence.hold(conn)
	if err := sqlstore.Migrate(ctx, sdb, "postgres"); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}
