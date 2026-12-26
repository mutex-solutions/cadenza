package postgres

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// openCLocale makes a database with the C locale, where Postgres takes only
// ASCII for letters. Several managed services create databases this way.
func openCLocale(t *testing.T) (dsn string) {
	t.Helper()
	admin := os.Getenv("CADENZA_TEST_POSTGRES")
	if admin == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	return storetest.PostgresDB(t, admin, "TEMPLATE template0 ENCODING 'UTF8' LC_COLLATE 'C' LC_CTYPE 'C'").String()
}

// Search finds the same on a database with the C locale (issue #347).
func TestSearchOnCLocale(t *testing.T) {
	dsn := openCLocale(t)
	storetest.Search(t, func(t *testing.T) storetest.Store { return openReset(t, dsn) })
}

// Artifacts from before the search words are found after the upgrade.
func TestUpgradeSearch(t *testing.T) {
	upgraded(t, storetest.SeedOldSearch, func(t *testing.T, s *Store) { storetest.CheckOldSearch(t, s) })
}

// upgraded seeds a database at an older schema, with UTF-8 and with the C
// locale, then opens it with this version and checks it.
func upgraded(t *testing.T, seed func(*testing.T, *sql.DB, string), check func(*testing.T, *Store)) {
	t.Helper()
	for _, c := range []struct {
		name string
		dsn  func(t *testing.T) string
	}{
		{"utf8", func(*testing.T) string { return os.Getenv("CADENZA_TEST_POSTGRES") }},
		{"c locale", openCLocale},
	} {
		t.Run(c.name, func(t *testing.T) {
			dsn := c.dsn(t)
			if dsn == "" {
				t.Skip("CADENZA_TEST_POSTGRES not set")
			}
			reset(t, dsn)
			db, err := openDB(dsn, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			seed(t, db, "postgres")
			s, err := Open(context.Background(), dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			check(t, s)
		})
	}
}

func openReset(t *testing.T, dsn string) *Store {
	t.Helper()
	reset(t, dsn)
	s, err := Open(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
