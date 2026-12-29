package harness

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

func TestSharedReadsBatchTheirQueriesPostgres(t *testing.T) {
	for _, n := range []int{1, 50, 500} {
		t.Run(fmt.Sprint(n), func(t *testing.T) { measureSharing(t, n, sharingPostgres(t)) })
	}
}

func sharingPostgres(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("CADENZA_TEST_POSTGRES")
	if raw == "" {
		t.Skip("set CADENZA_TEST_POSTGRES to test PostgreSQL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	schema := kernel.NewID("sharing")
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

// countPrepared counts statements that SQLite compiles once: these tests send
// the same ones thousands of times to fill their databases.
func countPrepared(c *sqlcount.Counter) sqlstore.DriverWrapper {
	return func(d driver.Driver) driver.Driver { return c.Wrap(migrated.Prepared(d)) }
}

type sharingStore interface {
	storetest.Store
	Close() error
}

func openSharingStore(ctx context.Context, path string, wrap sqlstore.DriverWrapper) (sharingStore, error) {
	if file, ok := strings.CutPrefix(path, "sqlite:"); ok {
		if wrap == nil {
			wrap = func(d driver.Driver) driver.Driver { return d }
		}
		return sqlite.OpenWrapped(ctx, file, func(d driver.Driver) driver.Driver { return wrap(migrated.Prepared(d)) }, nil)
	}
	return postgres.OpenWrapped(ctx, path, wrap)
}
