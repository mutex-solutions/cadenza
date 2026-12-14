package dataset

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneKeepsOnlyRecentlyUsedSets(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	mk := func(name string, used time.Time) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := markUsed(p, used); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(p, usedFile), used, used); err != nil {
			t.Fatal(err)
		}
	}
	mk("fresh", now.Add(-time.Minute))
	mk("stale", now.Add(-48*time.Hour))
	if err := os.MkdirAll(filepath.Join(dir, ".building-123"), 0o700); err != nil { // an interrupted build
		t.Fatal(err)
	}
	old := now.Add(-72 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, ".building-123"), old, old); err != nil {
		t.Fatal(err)
	}
	removed, err := Prune(dir, 2*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 {
		t.Fatalf("removed %v", removed)
	}
	if _, err := os.Stat(filepath.Join(dir, "fresh")); err != nil {
		t.Fatal("pruned a set in use")
	}
	if r, err := Prune(filepath.Join(dir, "missing"), time.Hour, now); err != nil || r != nil {
		t.Fatalf("missing dir: %v %v", r, err)
	}
}

func TestEnsureMarksTheSetUsed(t *testing.T) {
	dir := t.TempDir()
	c, err := Ensure(t.Context(), dir, Shape{Artifacts: 10, Machines: 2, SessionsPerMachine: 1, Seed: 9})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(c.DB), usedFile)); err != nil {
		t.Fatal("not marked used")
	}
	if removed, _ := Prune(dir, time.Hour, time.Now()); len(removed) != 0 {
		t.Fatalf("pruned a set just used: %v", removed)
	}
}
