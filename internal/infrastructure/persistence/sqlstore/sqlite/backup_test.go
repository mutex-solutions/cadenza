package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

// snapshotOf makes a database in dir and snapshots it, returning the copy
// and its schema version.
func snapshotOf(t *testing.T, dir string) (string, int64) {
	t.Helper()
	path := filepath.Join(dir, "cadenza.db")
	migrated.File(t, path)
	st, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Settings().SetSetting(context.Background(), "k", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	cp := filepath.Join(t.TempDir(), "copy.sqlite")
	v, _, err := Snapshot(context.Background(), path, cp)
	if err != nil {
		t.Fatal(err)
	}
	return cp, v
}

// Paths with ?, # or % are files, not URI parts.
func TestSnapshotOfAPathWithURICharacters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a?b#c%20d")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "cadenza.db")
	migrated.File(t, path)
	// Open does not escape (the server's paths have none of these), so look
	// through the same URI builder the snapshot uses: at any other path it
	// would find an empty database.
	sdb, err := sqlstore.OpenDB("sqlite", fileURI(path, "_pragma=busy_timeout(5000)"), nil)
	if err != nil {
		t.Fatal(err)
	}
	at, err := sqlstore.SchemaVersion(context.Background(), sdb)
	if err != nil || at == 0 {
		t.Fatalf("the database must be at the literal path: version %d, %v", at, err)
	}
	if err := sdb.Close(); err != nil {
		t.Fatal(err)
	}
	v, _, err := Snapshot(context.Background(), path, filepath.Join(t.TempDir(), "copy.sqlite"))
	if err != nil || v != at {
		t.Fatalf("%d %v, want version %d", v, err, at)
	}
}

func TestRestoreChecksTheCopy(t *testing.T) {
	cp, v := snapshotOf(t, t.TempDir())
	if _, err := Restore(context.Background(), cp, filepath.Join(t.TempDir(), "x.db"), v+1, false, nil); err == nil ||
		!strings.Contains(err.Error(), "manifest says") {
		t.Fatalf("a version that differs from the manifest must fail: %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.sqlite")
	b, _ := os.ReadFile(cp)
	for i := 4096; i < len(b); i++ { // keep the header page, wreck the rest
		b[i] ^= 0x5a
	}
	if err := os.WriteFile(bad, b, 0o600); err != nil { //nolint:gosec // a test file in a temp folder
		t.Fatal(err)
	}
	if _, err := Restore(context.Background(), bad, filepath.Join(t.TempDir(), "x.db"), v, false, nil); err == nil {
		t.Fatal("a damaged copy must fail")
	}
}

// --force keeps the replaced database as .before-restore.
func TestForcedRestoreKeepsTheOldDatabase(t *testing.T) {
	cp, v := snapshotOf(t, t.TempDir())
	target := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, target)
	old, err := Open(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Settings().SetSetting(context.Background(), "k", "old"); err != nil {
		t.Fatal(err)
	}
	old.Close()
	// Tried twice, as after a restore that failed later on: the database
	// kept first stays the one from before any restore.
	for range 2 {
		if _, err := Restore(context.Background(), cp, target, v, true, nil); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]string{target: "v1", target + BeforeRestoreSuffix: "old", target + BeforeRestoreSuffix + ".1": "v1"} {
		st, err := Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := st.Settings().GetSetting(context.Background(), "k")
		st.Close()
		if err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", path, got, err, want)
		}
	}
}
