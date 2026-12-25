package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/pkg/filelock"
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

func lockDatabaseFile(path string) (*os.File, error) {
	f, err := filelock.Try(path + ".lock")
	if errors.Is(err, filelock.ErrLocked) {
		return nil, sqlstore.OtherWriterError()
	}
	if err != nil {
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
