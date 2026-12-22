package postgres

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// cLocaleDB is made next to the database CADENZA_TEST_POSTGRES names.
const cLocaleDB = "cadenza_c_locale_test"

// openCLocale makes a database with the C locale, where Postgres takes only
// ASCII for letters. Several managed services create databases this way.
func openCLocale(t *testing.T) (dsn string) {
	t.Helper()
	admin := os.Getenv("CADENZA_TEST_POSTGRES")
	if admin == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	db, err := sql.Open("pgx", admin)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{"DROP DATABASE IF EXISTS " + cLocaleDB + " WITH (FORCE)",
		"CREATE DATABASE " + cLocaleDB + " TEMPLATE template0 ENCODING 'UTF8' LC_COLLATE 'C' LC_CTYPE 'C'"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + cLocaleDB
	return u.String()
}

// Search finds the same on a database with the C locale (issue #347).
func TestSearchOnCLocale(t *testing.T) {
	dsn := openCLocale(t)
	storetest.Search(t, func(t *testing.T) storetest.Store { return openReset(t, dsn) })
}

// Artifacts from before the search words are found after the upgrade.
func TestUpgradeSearch(t *testing.T) {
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
			db, err := sql.Open("pgx", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			storetest.SeedOldSearch(t, db, "postgres")
			s, err := Open(context.Background(), dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			storetest.CheckOldSearch(t, s)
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
