package migrated_test

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

func memory(t *testing.T, wrap sqlstore.DriverWrapper) *sql.DB {
	t.Helper()
	db, err := sqlstore.OpenDB("sqlite", "file::memory:?_pragma=foreign_keys(1)", wrap)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	return db
}

// contents is every table, index and trigger with its SQL, and every row of
// every table. The search index is a virtual table over tables of its own.
func contents(t *testing.T, db *sql.DB) []string {
	t.Helper()
	out := rows(t, db, `SELECT type, name, sql FROM sqlite_master ORDER BY type, name`)
	for _, table := range rows(t, db, `SELECT name FROM sqlite_master WHERE type = 'table' AND sql NOT LIKE 'CREATE VIRTUAL%' ORDER BY name`) {
		for _, row := range rows(t, db, `SELECT * FROM "`+table+`"`) {
			out = append(out, table+": "+row)
		}
	}
	return out
}

func rows(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rs, err := db.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rs.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		text := make([]string, len(vals))
		for i, v := range vals {
			text[i] = fmt.Sprint(v)
		}
		out = append(out, strings.Join(text, " "))
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// A copy is what the migrations make, and they have nothing left to do on it.
func TestACopyIsWhatTheMigrationsMake(t *testing.T) {
	plain := memory(t, nil)
	if err := sqlstore.Migrate(t.Context(), plain, "sqlite"); err != nil {
		t.Fatal(err)
	}
	want := contents(t, plain)
	copied := memory(t, migrated.Driver)
	if got := contents(t, copied); !reflect.DeepEqual(got, want) {
		t.Fatalf("the copy differs from a migrated database:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if err := sqlstore.Migrate(t.Context(), copied, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if got := contents(t, copied); !reflect.DeepEqual(got, want) {
		t.Fatal("migrating the copy changed it")
	}
}

// What one test writes, no other sees, and a copy grows like any database.
func TestCopiesAreApart(t *testing.T) {
	one, two := memory(t, migrated.Driver), memory(t, migrated.Driver)
	const big = 4 << 20
	if _, err := one.ExecContext(t.Context(), `CREATE TABLE mine (x BLOB); INSERT INTO mine VALUES (zeroblob(?))`, big); err != nil {
		t.Fatal(err)
	}
	if got := rows(t, one, `SELECT length(x) FROM mine`); len(got) != 1 || got[0] != fmt.Sprint(big) {
		t.Fatalf("wrote %d bytes, read %v", big, got)
	}
	if got := rows(t, two, `SELECT name FROM sqlite_master WHERE name = 'mine'`); len(got) != 0 {
		t.Fatal("a second copy has the first one's table")
	}
}

// Foreign keys stay checked: loading the copy keeps the connection's settings.
func TestACopyKeepsItsConnectionsSettings(t *testing.T) {
	if got := rows(t, memory(t, migrated.Driver), `PRAGMA foreign_keys`); len(got) != 1 || got[0] != "1" {
		t.Fatalf("foreign_keys %v", got)
	}
}

// A file is never replaced behind the store's back: only File fills one.
func TestDriverLeavesFilesAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain.db")
	db, err := sqlstore.OpenDB("sqlite", "file:"+path, migrated.Driver)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := rows(t, db, `SELECT name FROM sqlite_master`); len(got) != 0 {
		t.Fatalf("a new file has %v", got)
	}
}

// The store opens a file made by File.
func TestAStoreOpensAMigratedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "cadenza.db")
	migrated.File(t, path)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	got := contents(t, db)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if want := contents(t, memory(t, migrated.Driver)); !reflect.DeepEqual(got, want) {
		t.Fatal("the file is not the migrated database")
	}
	st, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
}
