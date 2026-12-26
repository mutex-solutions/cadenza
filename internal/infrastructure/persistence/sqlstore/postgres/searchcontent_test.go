package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// The index of search inside the content loses what is deleted and equals
// what building it again gives.
func TestSearchIndex(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	storetest.SearchIndex(t, func(t *testing.T) (storetest.Store, sqlstore.Execer, sqlstore.Dialect) {
		s := openReset(t, url)
		return s, s.p, dialect
	})
}

// Text from before search inside the content is found after the upgrade.
func TestUpgradeContent(t *testing.T) {
	upgraded(t, storetest.SeedOldContent, func(t *testing.T, s *Store) { storetest.CheckOldContent(t, s) })
}

// Search finds the text of an account imported from SQLite.
func TestContentAfterImport(t *testing.T) {
	to := openTest(t)
	from, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { from.Close() })
	storetest.ContentAfterImport(t, from, to)
}

// Older artifacts are read while the server runs.
func TestSearchFill(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	storetest.SearchFill(t, func(t *testing.T) (storetest.Store, *sqlstore.Pools, sqlstore.Dialect) {
		s := openReset(t, url)
		return s, s.p, dialect
	})
}
