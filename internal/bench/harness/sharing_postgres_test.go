package harness

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestSharedReadsBatchTheirQueriesPostgres(t *testing.T) {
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
	defer db.Close()
	for _, n := range []int{1, 50, 500} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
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
			measureSharing(t, n, u.String())
		})
	}
}

type sharingStore interface {
	storetest.Store
	Close() error
}

func openSharingStore(ctx context.Context, path string, wrap sqlstore.DriverWrapper) (sharingStore, error) {
	if file, ok := strings.CutPrefix(path, "sqlite:"); ok {
		return sqlite.OpenWrapped(ctx, file, wrap, nil)
	}
	return postgres.OpenWrapped(ctx, path, wrap)
}
