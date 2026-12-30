package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Store is what both database engines provide.
type Store interface {
	ConfigureSecrets(context.Context, []byte, []byte, map[string]string) error
	Access() access.Store
	Account() account.Store
	Archive() account.Archive
	Library() library.Store
	Permission() permission.Store
	Files() files.Repo
	Catalog() catalogdomain.Repo
	Notify() notifydomain.Repo
	Events() eventlogdomain.Reader
	Settings() sqlstore.Settings
	Legal() legal.Repo
	Sharing() sharing.Store
	Keys() keyuse.Store
	// SearchFill reads the artifacts search can't look inside yet, while the
	// server runs.
	SearchFill() *sqlstore.SearchFill
	// LeftBehind deletes what is stored under accounts that were deleted.
	LeftBehind() *sqlstore.LeftBehind
	Ping(ctx context.Context) error
	// LastWrite is when a write last succeeded in this process, whoever made
	// it; zero before the first.
	LastWrite() time.Time
	// Place names the open database, so that a copy of it is told from the
	// original (the update check waits a day again there).
	Place(ctx context.Context) (string, error)
	// PoolStats are the connection pools' counters, by pool name (metrics).
	PoolStats() map[string]sql.DBStats
	// ClaimWriter makes this process the database's only writer (the live
	// event bus orders events in one process), until release.
	ClaimWriter(ctx context.Context) (release func() error, err error)
	// WriterLost delivers an error if the active claim is lost while running
	// (Postgres); nil when the claim cannot be lost.
	WriterLost() <-chan error
	Close() error
}

// Database is the opened store with this process's claim to be its only
// writer.
type Database struct {
	Store   Store
	Release func() error
	// Lost delivers an error if the writer claim is lost while the server runs.
	Lost <-chan error
}

// Close gives up the claim on the database and releases it.
func (d *Database) Close() error {
	return errors.Join(d.Release(), d.Store.Close())
}

// OpenDatabase opens SQLite or Postgres and claims it as the only writer.
// The cleanup closes it when a later part of the server fails to build.
func OpenDatabase(ctx context.Context, s Settings, wrap sqlstore.DriverWrapper, log *slog.Logger) (*Database, func(), error) {
	st, err := openStore(ctx, s, wrap, log)
	if err != nil {
		return nil, nil, err
	}
	release, err := st.ClaimWriter(ctx)
	if err != nil {
		st.Close()
		return nil, nil, err
	}
	db := &Database{Store: st, Release: release, Lost: st.WriterLost()}
	if err := configureKeys(ctx, s, st, log); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return db, func() { _ = db.Close() }, nil
}

// writerWaitEvery is how often a starting server tries again for a Postgres
// writer lock another session holds.
const writerWaitEvery = 10 * time.Second

func openStore(ctx context.Context, s Settings, wrap sqlstore.DriverWrapper, log *slog.Logger) (Store, error) {
	if path, ok := strings.CutPrefix(s.Database, "sqlite:"); ok {
		if path != ":memory:" {
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return nil, fmt.Errorf("create database folder: %w", err)
			}
		}
		return sqlite.OpenWrapped(ctx, path, wrap, log)
	}
	return postgres.OpenWaiting(ctx, s.Database, wrap, postgres.WriterWait{For: s.DatabaseLockWait, Every: writerWaitEvery, Log: log})
}
