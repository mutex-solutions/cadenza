package backup_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestRestoreWaitsForFilesAndFolders(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			dst := seeded(t, eng)
			archive := filepath.Join(t.TempDir(), "backup.tar.gz")
			if _, err := backup.Create(ctx, dst, archive, "0.9.0"); err != nil {
				t.Fatal(err)
			}
			file := onlyFile(t, dst)
			if err := os.RemoveAll(dst.BlobDir); err != nil {
				t.Fatal(err)
			}
			after := filepath.Join(t.TempDir(), "after.tar.gz")
			failure := errors.New("flush failed")
			for _, failAt := range []string{file, filepath.Dir(file)} {
				_, err := backup.RestoreSyncing(ctx, dst, archive, func(path string) error {
					if path == failAt {
						return failure
					}
					return nil
				})
				if !errors.Is(err, failure) {
					t.Errorf("flush %s: want failure, got %v", failAt, err)
				}
				if err := starts(eng, dst); !kernel.Is(err, kernel.KindConflict) {
					t.Errorf("start after flush failure: %v", err)
				}
				if _, err := backup.Create(ctx, dst, after, "0.9.0"); !kernel.Is(err, kernel.KindConflict) {
					t.Errorf("backup after flush failure: %v", err)
				}
			}
			checkRetryFlushes(t, dst, archive, file)
			if err := starts(eng, dst); err != nil {
				t.Fatal(err)
			}
			if _, err := backup.Create(ctx, dst, after, "0.9.0"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func checkRetryFlushes(t *testing.T, dst backup.Target, archive, file string) {
	t.Helper()
	// On retry the file already matches its hash. It still needs flushing.
	later := filepath.Join(dst.BlobDir, "sha256", "ab")
	if err := os.MkdirAll(later, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(later, "broken"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var flushed []string
	_, err := backup.RestoreSyncing(ctx, dst, archive, func(path string) error {
		flushed = append(flushed, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	aside := filepath.Join(dst.BlobDir, "damaged-before-restore")
	for _, folder := range []string{later, aside, filepath.Join(aside, "ab")} {
		if !slices.Contains(flushed, folder) {
			t.Errorf("missing flush of %s", folder)
		}
	}
	last := -1
	for _, path := range []string{file, filepath.Dir(file), filepath.Join(dst.BlobDir, "sha256"), dst.BlobDir, filepath.Dir(dst.BlobDir)} {
		i := slices.Index(flushed, path)
		if i <= last {
			t.Fatalf("missing or out of order: %s in %v", path, flushed)
		}
		last = i
	}
}
