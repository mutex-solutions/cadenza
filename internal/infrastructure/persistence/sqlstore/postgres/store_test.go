package postgres

import (
	"context"
	"database/sql"
	"github.com/jackc/pgx/v5"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// The suite runs only when CADENZA_TEST_POSTGRES points at a database the
// tests may wipe, e.g. postgres://postgres:cadenza@localhost:5432/cadenza?sslmode=disable
func TestStoreSuite(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	storetest.Run(t, func(t *testing.T) storetest.Store {
		reset(t, url)
		s, err := Open(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	})
}

// A database from v0.1 upgrades with its data.
func TestUpgradeFromV01(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	storetest.Upgrade(t, db, "postgres", func(t *testing.T) storetest.Store {
		s, err := Open(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	})
}

func reset(t *testing.T, url string) {
	t.Helper()
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	// A forced restore in an earlier test leaves its safety copies behind;
	// drop them so the next test's copies get the names it expects.
	rows, err := db.Query(`SELECT nspname FROM pg_namespace WHERE nspname LIKE $1`, BeforeRestoreSchema+"%")
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, name := range kept {
		if _, err := db.Exec(`DROP SCHEMA ` + pgx.Identifier{name}.Sanitize() + ` CASCADE`); err != nil {
			t.Fatal(err)
		}
	}
}
