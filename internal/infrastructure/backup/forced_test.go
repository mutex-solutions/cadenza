package backup_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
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
