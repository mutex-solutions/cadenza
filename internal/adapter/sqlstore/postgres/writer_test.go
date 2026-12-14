package postgres

import (
	"context"
	"os"
	"strings"
	"testing"
)

func openForTest(t *testing.T, url string) *Store {
	t.Helper()
	s, err := Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestClaimWriterAllowsOneServer(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	first, second := openForTest(t, url), openForTest(t, url)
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

func TestClaimWriterRefusesACachedSequence(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	s := openForTest(t, url)
	if _, err := s.p.Write.ExecContext(ctx, "ALTER TABLE events ALTER COLUMN seq SET CACHE 20"); err != nil {
		t.Fatal(err)
	}
	_, err := s.ClaimWriter(ctx)
	if err == nil || !strings.Contains(err.Error(), "caches 20 numbers") {
		t.Fatalf("want the sequence cache error, got %v", err)
	}
}
