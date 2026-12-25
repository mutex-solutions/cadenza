package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	return openReset(t, url)
}

// An account moves from a Local server on SQLite to a Postgres one, as from
// Local to Hosted.
func TestArchiveFromSQLite(t *testing.T) {
	to := openTest(t)
	from, err := sqlite.OpenWrapped(context.Background(), ":memory:", migrated.Driver, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { from.Close() })
	storetest.RoundTrip(t, from, to)
}

// The same export made while a deleted artifact waits for its purge still
// imports into Postgres.
func TestArchiveAfterDeleteFromSQLite(t *testing.T) {
	to := openTest(t)
	from, err := sqlite.OpenWrapped(context.Background(), ":memory:", migrated.Driver, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { from.Close() })
	storetest.RoundTripAfterDelete(t, from, to)
}

// Search finds an imported account's artifacts.
func TestSearchAfterImport(t *testing.T) {
	to := openTest(t)
	from, err := sqlite.OpenWrapped(context.Background(), ":memory:", migrated.Driver, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { from.Close() })
	storetest.SearchAfterImport(t, from, to)
}

// Every Postgres table is exported or left out on purpose.
func TestArchiveCoversEveryTable(t *testing.T) {
	s := openTest(t)
	rows, err := s.p.QueryContext(context.Background(),
		`SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'`)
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
