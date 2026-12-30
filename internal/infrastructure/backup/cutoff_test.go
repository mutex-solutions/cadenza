package backup_test

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// cutRestore is what TestRestoreForCutOff restores, and the step it ends at.
type cutRestore struct {
	Target backup.Target
	File   string
	Step   string
}

// TestRestoreForCutOff is no test: restoreCutOffAt runs it in a process of its
// own, which ends itself the hard way once it is at the step.
func TestRestoreForCutOff(t *testing.T) {
	in := os.Getenv("CADENZA_TEST_CUT_RESTORE")
	if in == "" {
		t.Skip("run by TestARestoreCutOffAtAnyStep")
	}
	var c cutRestore
	if err := json.Unmarshal([]byte(in), &c); err != nil {
		t.Fatal(err)
	}
	_, err := backup.RestoreReaching(ctx, c.Target, c.File, true, func(step string) {
		if step != c.Step {
			return
		}
		self, err := os.FindProcess(os.Getpid())
		if err == nil {
			err = self.Kill()
		}
		if err != nil {
			t.Error(err)
			return
		}
		select {}
	})
	t.Fatalf("the restore never came to %q: %v", c.Step, err)
}

func restoreCutOffAt(t *testing.T, step string, target backup.Target, file string) {
	t.Helper()
	in, err := json.Marshal(cutRestore{target, file, step})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRestoreForCutOff$") //nolint:gosec // this test itself
	cmd.Env = append(os.Environ(), "CADENZA_TEST_CUT_RESTORE="+string(in))
	out, err := cmd.CombinedOutput()
	if err == nil || strings.Contains(string(out), "never came to") {
		t.Fatalf("the restore was not cut off: %v %s", err, out)
	}
}

// starts opens target's database as a server does.
func starts(eng engine, target backup.Target) error {
	var st stores
	var err error
	if eng.name == "sqlite" {
		st, err = sqlite.Open(ctx, strings.TrimPrefix(target.Database, "sqlite:"))
	} else {
		st, err = postgres.Open(ctx, target.Database)
	}
	if err != nil {
		return err
	}
	return st.Close()
}

// A restore that is ended by force after its first change leaves a note: no
// server starts and no backup is made until it ran again. Then all is there,
// and the database it replaced is still kept whole.
func TestARestoreCutOffAtAnyStep(t *testing.T) {
	steps := map[string][]string{
		"sqlite":   {"begun", "old database aside", "database in place", "database up to date", "files in place"},
		"postgres": {"old database aside", "tables made", "rows loaded", "database up to date", "files in place"},
	}
	for _, eng := range engines() {
		src := seeded(t, eng)
		file := filepath.Join(t.TempDir(), "b.tar.gz")
		if _, err := backup.Create(ctx, src, file, "0.9.0"); err != nil {
			t.Fatal(err)
		}
		want := filepath.Base(onlyFile(t, src))
		for _, step := range steps[eng.name] {
			t.Run(eng.name+"/"+step, func(t *testing.T) {
				dst := seeded(t, eng)
				old := dump(t, eng.raw(t, dst), eng.name)
				if err := os.Remove(onlyFile(t, dst)); err != nil {
					t.Fatal(err)
				}
				restoreCutOffAt(t, step, dst, file)

				if err := starts(eng, dst); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "restore <backup file> --force") {
					t.Errorf("a server would start: %v", err)
				}
				after := filepath.Join(t.TempDir(), "after.tar.gz")
				if _, err := backup.Create(ctx, dst, after, "0.9.0"); !kernel.Is(err, kernel.KindConflict) {
					t.Errorf("a backup of half a server: %v", err)
				}
				if _, err := backup.Restore(ctx, dst, file, true); err != nil {
					t.Fatalf("restore again: %v", err)
				}
				if err := starts(eng, dst); err != nil {
					t.Errorf("after the second restore: %v", err)
				}
				if got := filepath.Base(onlyFile(t, dst)); got != want {
					t.Errorf("stored file %s, want %s", got, want)
				}
				if _, err := backup.Create(ctx, dst, after, "0.9.0"); err != nil {
					t.Errorf("no backup after the second restore: %v", err)
				}
				kept := dst
				if eng.name == "sqlite" {
					kept.Database += ".before-restore"
				} else {
					kept.Database += "&search_path=cadenza_before_restore"
				}
				if got := dump(t, eng.raw(t, kept), eng.name); !maps.EqualFunc(old, got, slices.Equal) {
					t.Error("the database that was replaced is not kept as it was")
				}
			})
		}
	}
}

// A restore that fails before it changes anything leaves the server as it
// was, free to start. One that fails later leaves the note.
func TestARestoreThatFailsByItself(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			dst := seeded(t, eng)
			file := filepath.Join(t.TempDir(), "b.tar.gz")
			if _, err := backup.Create(ctx, dst, file, "0.9.0"); err != nil {
				t.Fatal(err)
			}
			if _, err := backup.Restore(ctx, dst, file, false); err == nil {
				t.Fatal("a full server is restored over without force")
			}
			if err := starts(eng, dst); err != nil {
				t.Errorf("nothing changed, but the server doesn't start: %v", err)
			}
			keptNothing(t, eng, dst)

			if err := os.RemoveAll(dst.BlobDir); err != nil {
				t.Fatal(err)
			}
			// A file where the folder of the stored files belongs.
			_, err := backup.RestoreReaching(ctx, dst, file, true, func(step string) {
				if step == "database up to date" {
					if err := os.WriteFile(dst.BlobDir, nil, 0o600); err != nil {
						t.Error(err)
					}
				}
			})
			if err == nil || !strings.Contains(err.Error(), "the server doesn't start until they are") || !strings.Contains(err.Error(), "--force") {
				t.Errorf("want it said what to do: %v", err)
			}
			if err := starts(eng, dst); err == nil {
				t.Error("a server would start without its files")
			}
			if left, err := filepath.Glob(filepath.Join(dst.WorkDir, "db", "*.restoring*")); err != nil || len(left) > 0 {
				t.Errorf("left behind: %v %v", left, err)
			}
		})
	}
}
