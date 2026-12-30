package backup_test

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// onlyFile is the one file stored in target's folder.
func onlyFile(t *testing.T, target backup.Target) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(target.BlobDir, "sha256", "*", "*"))
	if err != nil || len(found) != 1 {
		t.Fatalf("stored files: %v %v", found, err)
	}
	return found[0]
}

// seeded is a target of eng with one artifact and its file.
func seeded(t *testing.T, eng engine) backup.Target {
	t.Helper()
	target := eng.fresh(t)
	st := eng.open(t, target)
	seed(t, st, target.BlobDir, "first")
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return target
}

// A forced restore puts the backup's bytes over a stored file that was cut
// off, changed or can't be read, and leaves a good one alone.
func TestForcedRestoreRepairsADamagedFile(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			target := seeded(t, eng)
			stored := onlyFile(t, target)
			want, err := os.ReadFile(stored)
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "b.tar.gz")
			if _, err := backup.Create(ctx, target, out, "0.9.0"); err != nil {
				t.Fatal(err)
			}
			for name, damage := range map[string]func() error{
				"cut off":         func() error { return os.Truncate(stored, 3) },
				"empty":           func() error { return os.Truncate(stored, 0) },
				"same size":       func() error { return os.WriteFile(stored, bytes.ToUpper(want), 0o600) }, //nolint:gosec // a test file in a temp folder
				"gone":            func() error { return os.Remove(stored) },
				"can't be opened": func() error { return os.Chmod(stored, 0) },
			} {
				// Each case starts from the good file, whatever the one before left.
				if err := errors.Join(os.RemoveAll(stored), os.WriteFile(stored, want, 0o600)); err != nil { //nolint:gosec // a test file in a temp folder
					t.Fatal(err)
				}
				if err := damage(); err != nil {
					t.Fatal(err)
				}
				if _, err := backup.Restore(ctx, target, out, true); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if got, err := os.ReadFile(stored); err != nil || !bytes.Equal(got, want) {
					t.Errorf("%s: the stored file holds %q after the restore, want %q: %v", name, got, want, err)
				}
			}
			good, err := os.Stat(stored)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := backup.Restore(ctx, target, out, true); err != nil {
				t.Fatal(err)
			}
			if after, err := os.Stat(stored); err != nil || !os.SameFile(good, after) {
				t.Errorf("a good file was replaced: %v", err)
			}
			// The repaired server can be backed up again.
			if _, err := backup.Create(ctx, target, filepath.Join(t.TempDir(), "again.tar.gz"), "0.9.0"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// What can't be replaced fails the restore and says so.
func TestForcedRestoreFailsWhenAFileCannotBeReplaced(t *testing.T) {
	eng := sqliteEngine()
	target := seeded(t, eng)
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	if _, err := backup.Create(ctx, target, out, "0.9.0"); err != nil {
		t.Fatal(err)
	}
	stored := onlyFile(t, target)
	if err := os.Remove(stored); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stored, "in the way"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Restore(ctx, target, out, true); err == nil {
		t.Fatal("a folder in the file's place must fail the restore")
	}
}

// With files in S3 the archive holds the database alone, and restores, also
// with force, on both engines.
func TestRestoreDrillWithFilesInS3(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			src, dst := seeded(t, eng), eng.fresh(t)
			src.BlobDir, dst.BlobDir = "", ""
			out := filepath.Join(t.TempDir(), "b.tar.gz")
			m, err := backup.Create(ctx, src, out, "0.9.0")
			if err != nil {
				t.Fatal(err)
			}
			if m.Storage != backup.StorageS3 || m.Files != 0 {
				t.Fatalf("manifest %+v", m)
			}
			for _, force := range []bool{false, true} {
				if _, err := backup.Restore(ctx, dst, out, force); err != nil {
					t.Fatalf("force %v: %v", force, err)
				}
				want, got := dump(t, eng.raw(t, src), eng.name), dump(t, eng.raw(t, dst), eng.name)
				for table, rows := range want {
					if !slices.Equal(rows, got[table]) {
						t.Errorf("force %v: table %s differs", force, table)
					}
				}
			}
		})
	}
}

// A folder of the storage that is a link leads out of it: the restore refuses
// before it changes anything, and the file behind the link stays as it was.
func TestForcedRestoreRefusesALinkedFolder(t *testing.T) {
	for _, eng := range engines() {
		for _, linked := range []string{"sha256", "one folder of it"} {
			t.Run(eng.name+"/"+linked, func(t *testing.T) {
				target := seeded(t, eng)
				out := filepath.Join(t.TempDir(), "b.tar.gz")
				if _, err := backup.Create(ctx, target, out, "0.9.0"); err != nil {
					t.Fatal(err)
				}
				stored := onlyFile(t, target)
				folder := filepath.Dir(stored)
				if linked == "sha256" {
					folder = filepath.Dir(folder)
				}
				outside := filepath.Join(t.TempDir(), "outside")
				if err := errors.Join(os.WriteFile(stored, []byte("unrelated"), 0o600), os.Rename(folder, outside), os.Symlink(outside, folder)); err != nil {
					t.Fatal(err)
				}
				before := dump(t, eng.raw(t, target), eng.name)
				if _, err := backup.Restore(ctx, target, out, true); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "is a link") {
					t.Errorf("want the link refused: %v", err)
				}
				if got, err := os.ReadFile(stored); err != nil || string(got) != "unrelated" {
					t.Errorf("the file outside holds %q: %v", got, err)
				}
				if !maps.EqualFunc(before, dump(t, eng.raw(t, target), eng.name), slices.Equal) {
					t.Error("the database changed")
				}
				keptNothing(t, eng, target)
			})
		}
	}
}

// keptNothing fails when a restore moved target's database aside.
func keptNothing(t *testing.T, eng engine, target backup.Target) {
	t.Helper()
	if eng.name == "sqlite" {
		if _, err := os.Stat(strings.TrimPrefix(target.Database, "sqlite:") + sqlite.BeforeRestoreSuffix); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the database was replaced: %v", err)
		}
		return
	}
	var n int
	if err := eng.raw(t, target).QueryRow(`SELECT COUNT(*) FROM pg_namespace WHERE nspname LIKE 'cadenza_before_restore%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("the tables were moved aside: %d %v", n, err)
	}
}

// No server gets the database before its files are in place too.
func TestRestoreKeepsServersOutUntilTheFilesAreInPlace(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			src, dst := seeded(t, eng), eng.fresh(t)
			out := filepath.Join(t.TempDir(), "b.tar.gz")
			if _, err := backup.Create(ctx, src, out, "0.9.0"); err != nil {
				t.Fatal(err)
			}
			start := func() error {
				if eng.name == "sqlite" {
					st, err := sqlite.Open(ctx, strings.TrimPrefix(dst.Database, "sqlite:"))
					if err != nil {
						return err
					}
					return st.Close()
				}
				st, err := postgres.Open(ctx, dst.Database)
				if err != nil {
					return err
				}
				return st.Close()
			}
			var before, after bool
			_, err := backup.RestoreReaching(ctx, dst, out, false, func(step string) {
				switch step {
				case "database up to date":
					before = true
					if _, err := os.Stat(filepath.Join(dst.BlobDir, "sha256")); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("the files are there already: %v", err)
					}
				case "files in place":
					after = true
				default:
					return
				}
				if err := start(); !errors.Is(err, sqlstore.ErrOtherWriter) {
					t.Errorf("writer claim released at %q before the mark was removed: %v", step, err)
				}
			})
			if err != nil || !before || !after {
				t.Fatalf("before %v, after %v: %v", before, after, err)
			}
			if err := start(); err != nil {
				t.Fatalf("after the restore: %v", err)
			}
		})
	}
}

// A table that isn't Cadenza's makes a Postgres backup no restore accepts, so
// none is made; one an older version made is refused before anything moves.
func TestPostgresTablesOfOthersAreRefused(t *testing.T) {
	admin := os.Getenv("CADENZA_TEST_POSTGRES")
	if admin == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	eng := postgresEngine(admin)
	src := seeded(t, eng)
	if _, err := eng.raw(t, src).Exec(`CREATE TABLE operator_notes (note text)`); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	if _, err := backup.Create(ctx, src, out, "0.9.0"); err == nil || !strings.Contains(err.Error(), "operator_notes") {
		t.Errorf("a backup no restore accepts must not succeed: %v", err)
	}
	if left, _ := filepath.Glob(out + "*"); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	dst := seeded(t, eng)
	latest, err := sqlstore.LatestVersion("postgres")
	if err != nil {
		t.Fatal(err)
	}
	tables, err := sqlstore.TablesAt("postgres", latest)
	if err != nil {
		t.Fatal(err)
	}
	in := postgres.RestoreInput{Dir: t.TempDir(), Tables: append(tables, "operator_notes"), SchemaVersion: latest, Force: true}
	if _, err := postgres.Restore(ctx, dst.Database, in); err == nil || !strings.Contains(err.Error(), "operator_notes") {
		t.Errorf("want the table named: %v", err)
	}
	keptNothing(t, eng, dst)
}
