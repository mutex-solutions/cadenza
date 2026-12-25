package postgres

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// The report of unused files reads the database of a server that is open and
// writing, as cadenza-server unused-files does.
func TestLeftovers(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	storetest.Leftovers(t, func(t *testing.T) (storetest.Store, files.ReadTraces) {
		reset(t, url)
		s, err := Open(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s, func(ctx context.Context, also []string) (files.Traces, error) { return ReadFileTraces(ctx, url, also) }
	})
}

// What the database user may not read could name any file: that ends the
// report, and is never taken for a database that names nothing.
func TestFileTracesNeedEveryRow(t *testing.T) {
	link := os.Getenv("CADENZA_TEST_POSTGRES")
	if link == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	role := kernel.NewID("reader") // roles are shared by all databases of a server
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("role", role)
	u.RawQuery = q.Encode()
	sha := strings.Repeat("ab", 32)
	for name, hide := range map[string]string{
		"a table":   `REVOKE SELECT ON settings FROM ` + role,
		"some rows": `ALTER TABLE settings ENABLE ROW LEVEL SECURITY`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			reset(t, link)
			s, err := Open(ctx, link)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			exec := func(sql string) {
				t.Helper()
				if _, err := s.p.Write.ExecContext(ctx, sql); err != nil {
					t.Fatalf("%s: %v", sql, err)
				}
			}
			exec(`CREATE ROLE ` + role)
			t.Cleanup(func() { exec(`DROP OWNED BY ` + role); exec(`DROP ROLE ` + role) })
			exec(`GRANT USAGE ON SCHEMA public TO ` + role)
			exec(`GRANT SELECT ON ALL TABLES IN SCHEMA public TO ` + role)
			if err := s.Settings().SetSetting(ctx, "note", sha); err != nil {
				t.Fatal(err)
			}
			if got, err := ReadFileTraces(ctx, u.String(), []string{sha}); err != nil || !got.Named[sha] {
				t.Fatalf("with every right: named %v, %v", got.Named, err)
			}
			exec(hide)
			if got, err := ReadFileTraces(ctx, u.String(), []string{sha}); err == nil {
				t.Fatalf("settings can't be read, but the answer is named = %v and no error", got.Named)
			}
		})
	}
}

// The whole database is read as it was at one moment.
func TestFileTracesReadOneMoment(t *testing.T) {
	ctx := context.Background()
	link := os.Getenv("CADENZA_TEST_POSTGRES")
	if link == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, link)
	s, err := Open(ctx, link)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := openDB(link, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	storetest.LeftoversSnapshot(t, s.p.Write, dialect, func(read func(sqlstore.Querier) error) error {
		return sqlstore.Snapshot(ctx, db, dialect, "postgres", read)
	})
}
