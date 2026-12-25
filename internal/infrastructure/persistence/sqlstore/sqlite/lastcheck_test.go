package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

// The last check before a delete reads every table but SQLite's own, and every
// spelling, however often it was quoted.
func TestLastCheckFindsEveryUse(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	table, nested := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	deep := `\u0063` + nested[1:]
	for range 7 {
		deep = strings.Replace(deep, `\`, `\u005c`, 1)
	}
	if err := s.Settings().SetSetting(ctx, "note", deep); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`CREATE TABLE sqlitecache (body TEXT)`, `INSERT INTO sqlitecache VALUES ('` + table + `')`} {
		if _, err := s.p.Write.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	named, err := s.Files().FilesNamed(ctx, []string{table, nested})
	if err != nil {
		t.Fatal(err)
	}
	if !named[table] {
		t.Error("a file named in the table sqlitecache would be deleted")
	}
	if !named[nested] {
		t.Error("a file whose name was quoted eight times would be deleted")
	}
}
