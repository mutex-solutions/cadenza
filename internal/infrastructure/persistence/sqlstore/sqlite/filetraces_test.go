package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// The report of unused files reads the database file of a server that is
// open and writing, as cadenza-server unused-files does.
func TestLeftovers(t *testing.T) {
	storetest.Leftovers(t, func(t *testing.T) (storetest.Store, files.ReadTraces) {
		path := filepath.Join(t.TempDir(), "cadenza.db")
		migrated.File(t, path)
		s, err := Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s, func(ctx context.Context, also []string) (files.Traces, error) { return ReadFileTraces(ctx, path, also) }
	})
}

// A database of another version is not read: its tables may mean something else.
func TestFileTracesRefuseAnotherSchema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.p.Write.ExecContext(ctx, `INSERT INTO schema_migrations (version) SELECT MAX(version) + 1 FROM schema_migrations`); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFileTraces(ctx, path, nil); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "schema version") {
		t.Fatalf("err = %v, want a schema version conflict", err)
	}
}

// A table added later is read whatever its name; only SQLite's own are not.
func TestFileTracesReadEveryTable(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sha := strings.Repeat("ab", 32)
	if _, err := s.p.Write.ExecContext(ctx, `CREATE TABLE sqlitecache (body TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.p.Write.ExecContext(ctx, `INSERT INTO sqlitecache VALUES (?)`, sha); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFileTraces(ctx, path, []string{sha}); err != nil || !got.Named[sha] {
		t.Fatalf("a file named in sqlitecache: named %v, %v", got.Named, err)
	}
}

// The reader can't write, whatever it is asked.
func TestFileTracesOpenReadOnly(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := sql.Open("sqlite", readOnlyURI(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `DELETE FROM files`); err == nil {
		t.Fatal("the report's connection could delete")
	}
}

// The whole database is read as it was at one moment.
func TestFileTracesReadOneMoment(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := sql.Open("sqlite", readOnlyURI(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	storetest.LeftoversSnapshot(t, s.p.Write, dialect, func(read func(sqlstore.Querier) error) error {
		return sqlstore.Snapshot(ctx, db, dialect, "sqlite", read)
	})
}
