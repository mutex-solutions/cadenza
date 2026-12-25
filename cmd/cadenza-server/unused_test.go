package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/app"
)

// unused-files lists old bytes nothing knows while the server is running,
// leaves newer ones out, and changes nothing.
func TestUnusedFilesCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CADENZA_DATA_DIR", dir)
	for want, args := range map[string][]string{"usage": {"unused-files", "x"}, "no server's data here": {"unused-files"}} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%v: %v, want %q", args, err, want)
		}
	}
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(context.Background(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close() // the server keeps its claim on the database meanwhile
	old, fresh := strings.Repeat("a", 64), strings.Repeat("b", 64)
	storeBytes(t, cfg.BlobDir(), old, 8*24*time.Hour)
	storeBytes(t, cfg.BlobDir(), fresh, 6*24*time.Hour)
	out := printed(t, "unused-files")
	list, _ := out["files"].([]any)
	if len(list) != 1 || out["bytes"] != float64(5) || out["kept_new"] != float64(1) || !strings.Contains(out["note"].(string), "nothing was deleted") {
		t.Fatalf("printed %v", out)
	}
	if f := list[0].(map[string]any); f["sha256"] != old || f["reason"] != "bytes" || f["stored"] != true {
		t.Fatalf("listed %v", f)
	}
	if got := len(listedIn(t, cfg.BlobDir())); got != 2 {
		t.Fatalf("%d files left in storage, want both", got)
	}
}

// storeBytes puts five bytes into the disk store's folder under sha, written
// age ago.
func storeBytes(t *testing.T, dir, sha string, age time.Duration) {
	t.Helper()
	path := filepath.Join(dir, "sha256", sha[:2], sha[2:])
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-age)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func listedIn(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "sha256", "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}
