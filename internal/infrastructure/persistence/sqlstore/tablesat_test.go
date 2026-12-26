package sqlstore_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	_ "github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	_ "github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// The tables read from the schema files are the ones a database really has,
// at every version: a backup is accepted or refused by that list.
func TestTablesAtNamesTheTablesOfEveryVersion(t *testing.T) {
	ctx := context.Background()
	check := func(t *testing.T, db *sql.DB, engine, list string) {
		t.Helper()
		latest, err := sqlstore.LatestVersion(engine)
		if err != nil {
			t.Fatal(err)
		}
		for v := int64(1); v <= latest; v++ {
			if err := sqlstore.MigrateTo(ctx, db, engine, v); err != nil {
				t.Fatal(err)
			}
			rows, err := db.QueryContext(ctx, list)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			for rows.Next() {
				var name string
				if err := rows.Scan(&name); err != nil {
					t.Fatal(err)
				}
				want = append(want, name)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			slices.Sort(want)
			got, err := sqlstore.TablesAt(engine, v)
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("version %d:\n got %v\nwant %v\n%v", v, got, want, err)
			}
		}
	}
	t.Run("sqlite", func(t *testing.T) {
		db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "x.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		check(t, db, "sqlite", `SELECT name FROM pragma_table_list WHERE schema = 'main' AND type = 'table'
			AND name NOT LIKE 'sqlite_%' AND name <> 'schema_migrations'`)
	})
	t.Run("postgres", func(t *testing.T) {
		admin := os.Getenv("CADENZA_TEST_POSTGRES")
		if admin == "" {
			t.Skip("CADENZA_TEST_POSTGRES not set")
		}
		u := storetest.PostgresDB(t, admin, "")
		db, err := sql.Open("pgx", u.String())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		check(t, db, "postgres", `SELECT tablename FROM pg_tables WHERE schemaname = current_schema() AND tablename <> 'schema_migrations'`)
	})
}
