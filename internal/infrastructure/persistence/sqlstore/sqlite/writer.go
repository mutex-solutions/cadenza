package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// ClaimWriter makes this process the database file's only writer, which
// eventlog.Bus relies on. SQLite itself lets several processes write to one
// file in turn, so the claim is an exclusive lock on "<file>.lock", held until
// release is called (on shutdown) and dropped by the OS if the process dies. A
// second server gets OtherWriterError. An in-memory database is private to
// this process and needs no claim.
func (s *Store) ClaimWriter(ctx context.Context) (release func() error, err error) {
	if f, ok := s.writerFence.(*openWriterFence); ok {
		if release := f.take(); release != nil {
			return release, nil
		}
	}
	path, err := s.filePath(ctx)
	if err != nil || path == "" {
		return func() error { return nil }, err
	}
	f, err := lockDatabaseFile(path)
	if err != nil {
		return nil, err
	}
	return f.Close, nil // closing the file releases the lock
}

// lockDatabaseFile opens and exclusively locks path + ".lock".
func lockDatabaseFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("claim database: %w", err)
	}
	if err := lockFile(f); err != nil {
		f.Close()
		if errors.Is(err, errLocked) {
			return nil, sqlstore.OtherWriterError()
		}
		return nil, fmt.Errorf("claim database: %w", err)
	}
	return f, nil
}

// WriterLost is nil: closing the lock file ends the claim with the process.
func (s *Store) WriterLost() <-chan error { return s.writerLost }

// filePath is the main database's file, or "" for an in-memory one.
func (s *Store) filePath(ctx context.Context) (string, error) {
	var seq int
	var name, file string
	if err := s.p.Write.QueryRowContext(ctx, "PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
		return "", fmt.Errorf("find the database file: %w", err)
	}
	return file, nil
}

// errLocked means another process holds the lock.
var errLocked = errors.New("locked by another process")
