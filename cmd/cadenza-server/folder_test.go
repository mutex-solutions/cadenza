package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
)

func TestStartNeedsAWritableDataFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := app.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_ADDR": "127.0.0.1:0"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := serve(cfg); err == nil || !strings.Contains(err.Error(), "writable") {
		t.Errorf("no advice: %v", err)
	}
}

func TestDataFolderAdviceForWritePermission(t *testing.T) {
	cfg := app.Config{DataDir: t.TempDir()}
	for _, dir := range []string{cfg.DataDir, t.TempDir()} {
		err := &os.PathError{Op: "open", Path: filepath.Join(dir, "file"), Err: os.ErrPermission}
		if dataFolderError(cfg, err) != (dir == cfg.DataDir) {
			t.Errorf("wrong advice for %v", err)
		}
	}
}
