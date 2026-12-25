package postgres

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What the database user may not read could name any file: the last check before
// a delete and the report of unused files fail then, and never say that nothing
// names the file.
func TestLastCheckNeedsEveryRow(t *testing.T) {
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
			db, err := openDB(u.String(), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			readers := map[string]func() (map[string]bool, error){
				"the last check": func() (map[string]bool, error) {
					return sqlstore.FilesNamed(ctx, sqlstore.SharedPool(db), dialect, []string{sha})
				},
				"the report": func() (map[string]bool, error) {
					traces, err := ReadFileTraces(ctx, u.String(), []string{sha})
					return traces.Named, err
				},
			}
			for reader, search := range readers {
				if got, err := search(); err != nil || !got[sha] {
					t.Fatalf("%s with every right: named %v, %v", reader, got, err)
				}
			}
			exec(hide)
			for reader, search := range readers {
				if got, err := search(); err == nil {
					t.Errorf("settings can't be read, but %s says named = %v and no error", reader, got)
				}
			}
		})
	}
}
