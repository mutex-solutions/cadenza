package backup_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
)

// A damaged file the backup doesn't hold (it was stored after the backup was
// made) must not stop every backup of the server a forced restore just put
// back: the restored database doesn't use it. It is moved aside, never
// deleted, and a good file the backup doesn't hold stays.
func TestForcedRestoreLeavesAServerThatCanBeBackedUp(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			target := seeded(t, eng)
			dir := t.TempDir()
			out := filepath.Join(dir, "monday.tar.gz")
			if _, err := backup.Create(ctx, target, out, "0.9.0"); err != nil {
				t.Fatal(err)
			}
			// Two files stored later: SHA-256 of "hello", cut off after three
			// bytes, and of "world", whole.
			hello := filepath.Join("2c", "f24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824")
			world := filepath.Join("48", "6ea46224d1bb4fb680f34f7c9ad96a8f24ec88be73ea8e5a6c65260e9cb8a7")
			later, good := filepath.Join(target.BlobDir, "sha256", hello), filepath.Join(target.BlobDir, "sha256", world)
			store := func(path, body string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			store(good, "world")
			aside := filepath.Join(target.BlobDir, "damaged-before-restore", hello)
			// The same file damaged again later doesn't replace the one kept first.
			for i, want := range []string{aside, aside + ".1"} {
				body := []string{"hel", "he"}[i]
				store(later, body)
				r, err := backup.Restore(ctx, target, out, true)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(r.MovedAside, []string{want}) {
					t.Fatalf("moved aside: %v, want %s", r.MovedAside, want)
				}
				if got, err := os.ReadFile(want); err != nil || string(got) != body {
					t.Fatalf("%s holds %q, want %q: %v", want, got, body, err)
				}
			}
			if got, err := os.ReadFile(good); err != nil || string(got) != "world" {
				t.Fatalf("a good file must stay: %q %v", got, err)
			}
			if _, err := backup.Create(ctx, target, filepath.Join(dir, "after.tar.gz"), "0.9.0"); err != nil {
				t.Fatalf("no backup is possible after the forced restore: %v", err)
			}
		})
	}
}
