package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

func TestStoreSuite(t *testing.T) {
	storetest.Run(t, func(t *testing.T) storetest.Store {
		// Each has a database of its own in memory. Not so on Postgres, where they take turns on one.
		t.Parallel()
		s, err := OpenWrapped(context.Background(), ":memory:", migrated.Driver, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	})
}

func openMemory(t *testing.T) *Store {
	t.Helper()
	s, err := OpenWrapped(context.Background(), ":memory:", migrated.Driver, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// SQLite can store text in a BIGINT column. No read should take a numeric
// prefix of that text for the owner's access level.
func TestMalformedAccessLevelIsRejected(t *testing.T) {
	ctx, s := t.Context(), openMemory(t)
	const owner = "o_1"
	if _, err := s.p.ExecContext(ctx, `INSERT INTO access_levels (owner_id, level, updated_at) VALUES (?, '4invalid', 0)`, owner); err != nil {
		t.Fatal(err)
	}
	if level, err := s.Permission().GetLevel(ctx, owner); err == nil {
		t.Errorf("GetLevel accepted level %d", level)
	}
	if facts, err := s.Library().LibraryRowFacts(ctx, owner, []string{"t_1"}, time.Time{}); err == nil {
		t.Errorf("LibraryRowFacts accepted level %d", facts["t_1"].Level)
	}
	if policy, err := s.Permission().PolicyFor(ctx, permissiondomain.Viewer{Owner: owner}, "t_1"); err == nil {
		t.Errorf("PolicyFor accepted level %d", policy.Level)
	}
	if policy, err := s.Permission().PolicyFor(ctx, permissiondomain.Viewer{Owner: owner}, "t_1", "t_2"); err == nil {
		t.Errorf("policy of two accepted level %d", policy.Level)
	}
}

// An account exported from one server imports whole into another.
func TestArchiveRoundTrip(t *testing.T) {
	storetest.RoundTrip(t, openMemory(t), openMemory(t))
}

// Exporting right after a delete leaves out the deleted artifact's remaining
// rows, so the export still imports.
func TestArchiveRoundTripAfterDelete(t *testing.T) {
	storetest.RoundTripAfterDelete(t, openMemory(t), openMemory(t))
}

// Search finds an imported account's artifacts.
func TestSearchAfterImport(t *testing.T) {
	storetest.SearchAfterImport(t, openMemory(t), openMemory(t))
}

// Every table is exported or left out on purpose.
func TestArchiveCoversEveryTable(t *testing.T) {
	s := openMemory(t)
	rows, err := s.p.QueryContext(context.Background(), `SELECT name FROM sqlite_master WHERE type = 'table'
AND name NOT LIKE 'sqlite_%' AND name NOT LIKE 'threads_search%'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	storetest.ArchiveCovers(t, tables)
}

// A database from v0.1 upgrades with its data.
func TestUpgradeFromV01(t *testing.T) { upgrade(t, storetest.Upgrade) }

// Drafts from v0.3.2 upgrade and still publish.
func TestUpgradeDrafts(t *testing.T) { upgrade(t, storetest.UpgradeDrafts) }

// Drafts from before canvases saved themselves stay private.
func TestUpgradeNotes(t *testing.T) { upgrade(t, storetest.UpgradeNotes) }

// upgrade runs check on an empty database and a way to open it as a store.
func upgrade(t *testing.T, check func(*testing.T, *sql.DB, string, func(*testing.T) storetest.Store)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	db, err := sqlstore.OpenDB("sqlite", dsnFor(path, roleWriter), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	check(t, db, "sqlite", func(t *testing.T) storetest.Store {
		s, err := Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	})
}

// Artifacts from before the search words are found after the upgrade, also
// when a backup taken before it is restored.
func TestUpgradeSearch(t *testing.T) {
	upgraded(t, storetest.SeedOldSearch, func(t *testing.T, s *Store) { storetest.CheckOldSearch(t, s) })
}

// upgraded seeds a database at an older schema, then opens it, and a
// restored backup of it, with this version and checks each.
func upgraded(t *testing.T, seed func(*testing.T, *sql.DB, string), check func(*testing.T, *Store)) {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	db, err := sqlstore.OpenDB("sqlite", dsnFor(path, roleWriter), nil)
	if err != nil {
		t.Fatal(err)
	}
	seed(t, db, "sqlite")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	cp, restored := filepath.Join(t.TempDir(), "copy.sqlite"), filepath.Join(t.TempDir(), "restored.db")
	v, _, err := Snapshot(ctx, path, cp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(ctx, cp, restored, v, false, nil); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, restored} {
		s, err := Open(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		check(t, s)
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFileDatabaseReopens(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Settings().SetSetting(ctx, "k", "v"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, err := s.Settings().GetSetting(ctx, "k"); err != nil || v != "v" {
		t.Fatalf("got %q, %v", v, err)
	}
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestDSN(t *testing.T) {
	if got := dsnFor(":memory:", roleMemory); !strings.HasPrefix(got, "file::memory:?_") {
		t.Fatalf("memory dsn %q", got)
	}
	tests := []struct {
		role       role
		want, lack []string
	}{
		{roleWriter, []string{"journal_mode%28WAL%29", "_txlock=immediate", "busy_timeout%285000%29", "wal_autocheckpoint%280%29",
			"journal_size_limit"}, []string{"query_only"}},
		{roleReader, []string{"query_only%281%29", "busy_timeout%285000%29"}, []string{"_txlock", "journal_mode"}},
		{roleCheckpointer, []string{"busy_timeout%280%29", "journal_size_limit"}, []string{"query_only", "_txlock"}},
	}
	for _, tt := range tests {
		got := dsnFor("/data/c.db", tt.role)
		for _, want := range tt.want {
			if !strings.Contains(got, want) {
				t.Errorf("role %d: dsn %q lacks %q", tt.role, got, want)
			}
		}
		for _, lack := range tt.lack {
			if strings.Contains(got, lack) {
				t.Errorf("role %d: dsn %q has %q", tt.role, got, lack)
			}
		}
	}
}

// An artifact deleted before the server kept what an undo needs can't be
// brought back, and is still purged.
func TestDeletedBeforeUndo(t *testing.T) {
	ctx, s := context.Background(), openMemory(t)
	storetest.DeletedBeforeUndo(t, s, func() error {
		_, err := s.p.ExecContext(ctx, `UPDATE deleted_artifacts SET snapshot = ''`)
		return err
	})
}

// An export is of one moment, on a file, where writes go on beside it.
func TestExportSnapshot(t *testing.T) {
	storetest.ExportSnapshot(t, func(t *testing.T) storetest.Store {
		path := filepath.Join(t.TempDir(), "server.db")
		migrated.File(t, path)
		s, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	})
}

// An artifact that can't be purged doesn't keep the others.
func TestPurgePastABadOne(t *testing.T) {
	ctx, s := context.Background(), openMemory(t)
	storetest.PurgePastABadOne(t, s, func(id string) error {
		_, err := s.p.ExecContext(ctx, `UPDATE deleted_artifacts SET snapshot = '{' WHERE artifact_id = ?`, id)
		return err
	})
}

// A search whose page fits in one statement has counts that fit too.
func TestSearchWithManyNames(t *testing.T) {
	storetest.SearchWithManyNames(t, openMemory(t), dialect)
}
