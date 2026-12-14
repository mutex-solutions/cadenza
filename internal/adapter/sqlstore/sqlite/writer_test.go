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
// what keeps a second server off it.
func TestClaimWriterAllowsOneServerPerFile(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	first, second := open(t, path), open(t, path)
	release, err := first.ClaimWriter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.ClaimWriter(ctx); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("second claim: want the one-writer error, got %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	again, err := second.ClaimWriter(ctx)
	if err != nil {
		t.Fatalf("claim after release: %v", err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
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
