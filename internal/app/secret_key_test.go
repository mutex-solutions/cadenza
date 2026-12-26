package app

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeyWarning(t *testing.T) {
	if !strings.Contains((Config{}).storageKind(), "not wrapped") {
		t.Error("missing Admin warning")
	}
}

func TestKeyLog(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": dir}))
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(&log, nil)))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if strings.Count(log.String(), "not wrapped") != 1 {
		t.Error("expected one warning")
	}
}

// A container's data folder may be emptied at every start while Postgres
// stays: a key made there would lock the server out of its own database.
func TestAutomaticKeyStaysWithTheDatabase(t *testing.T) {
	dir := t.TempDir()
	load := func(database string) Config {
		cfg, err := LoadConfig(env(map[string]string{
			"CADENZA_DATA_DIR": dir, "CADENZA_AUTO_SECRET_KEY": "1", "CADENZA_DATABASE": database,
		}))
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	key := filepath.Join(dir, "secret.key")
	for database, want := range map[string]string{
		"":                                       key,
		"sqlite:" + filepath.Join(dir, "own.db"): key,
		"sqlite:" + filepath.Join(t.TempDir(), "own.db"): "",
		"postgres://cadenza@db.example/cadenza":          "",
	} {
		if got := load(database).autoKey; got != want {
			t.Errorf("database %q: makes key %q, want %q", database, got, want)
		}
	}
	if err := os.WriteFile(key, []byte(strings.Repeat("a", 64)), 0600); err != nil {
		t.Fatal(err)
	}
	if cfg := load("postgres://cadenza@db.example/cadenza"); len(cfg.secretKey) == 0 {
		t.Error("an existing key is not used with Postgres")
	}
}
