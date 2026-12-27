package backup_test

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
)

// A server refuses to start on a database a later version updated. A backup of
// one is refused in the same words, also while the later server runs: this
// version can't restore it, and its file would name this version as the one
// that can.
func TestABackupOfADatabaseALaterVersionUpdatedIsRefused(t *testing.T) {
	for _, e := range engines() {
		t.Run(e.name, func(t *testing.T) {
			target := e.fresh(t)
			st := e.open(t, target)
			seed(t, st, target.BlobDir, "Launch")
			updateLikeALaterVersion(t, e.name, target)

			out := filepath.Join(t.TempDir(), "backup.tgz")
			_, running := backup.Create(ctx, target, out, "0.3.16")
			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			_, stopped := backup.Create(ctx, target, out, "0.3.16")
			start := startError(e.name, target)
			if start == nil {
				t.Fatal("the server starts on a database a later version updated")
			}
			for when, err := range map[string]error{"running": running, "stopped": stopped} {
				if err == nil {
					_, restore := backup.Restore(ctx, e.fresh(t), out, false)
					t.Errorf("%s: the backup succeeded, and restoring it with the same version says: %v", when, restore)
				} else if err.Error() != start.Error() {
					t.Errorf("%s: the backup says %q, starting the server says %q", when, err, start)
				}
			}
			if left, _ := filepath.Glob(out + "*"); len(left) != 0 {
				t.Errorf("a refused backup left files behind: %v", left)
			}
			if left, _ := filepath.Glob(filepath.Join(target.WorkDir, ".cadenza-backup-*")); len(left) != 0 {
				t.Errorf("a refused backup left its work folder behind: %v", left)
			}
		})
	}
}

// startError is what opening the target's database says, as a server does
// when it starts.
func startError(engine string, target backup.Target) error {
	if engine == "sqlite" {
		st, err := sqlite.Open(ctx, strings.TrimPrefix(target.Database, "sqlite:"))
		if err != nil {
			return err
		}
		return st.Close()
	}
	st, err := postgres.Open(ctx, target.Database)
	if err != nil {
		return err
	}
	return st.Close()
}

// updateLikeALaterVersion records a migration this version doesn't have.
func updateLikeALaterVersion(t *testing.T, engine string, target backup.Target) {
	t.Helper()
	driver, source := "pgx", target.Database
	if engine == "sqlite" {
		driver, source = "sqlite", "file:"+strings.TrimPrefix(target.Database, "sqlite:")
	}
	db, err := sql.Open(driver, source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations (version) SELECT MAX(version) + 1 FROM schema_migrations`); err != nil {
		t.Fatal(err)
	}
}
