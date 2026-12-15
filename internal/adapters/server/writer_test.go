package server

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
)

// Live events are ordered in one process, so a second server on the same
// database must refuse to start until the first has stopped.
func TestSecondServerOnTheSameDatabaseIsRefused(t *testing.T) {
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": t.TempDir()}))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	first, err := New(context.Background(), cfg, "test", log)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(context.Background(), cfg, "test", log); err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("second server: want the one-writer error, got %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := New(context.Background(), cfg, "test", log)
	if err != nil {
		t.Fatalf("after the first stopped: %v", err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
}
