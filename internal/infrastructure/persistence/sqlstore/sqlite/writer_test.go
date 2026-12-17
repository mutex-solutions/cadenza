package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// SQLite lets several processes write to one file in turn, so the claim is
// what keeps a second server off it. Open takes the lock before migrating.
func TestClaimWriterAllowsOneServerPerFile(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	first := open(t, path)
	release, err := first.ClaimWriter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, path); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("second open while the first runs: want the one-writer error, got %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	second := open(t, path)
	again, err := second.ClaimWriter(ctx)
	if err != nil {
		t.Fatalf("claim after release: %v", err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
	}
}

// Open takes the writer lock before migrating, so a second (for example
// newer) server is refused before it can touch the running server's schema.
func TestOpenRefusesASecondStoreWhileFirstRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cadenza.db")
	open(t, path) // holds the lock from Open, before any claim
	if _, err := Open(context.Background(), path); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("second open: want the one-writer error, got %v", err)
	}
}

func TestClaimWriterInMemoryNeedsNoLock(t *testing.T) {
	release, err := open(t, ":memory:").ClaimWriter(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}
