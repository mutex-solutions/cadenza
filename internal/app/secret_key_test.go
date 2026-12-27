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

// A key the server cannot read names the automatic path, not the variable the
// owner never set: a Docker key copied back keeps the host user's ownership,
// which the image's user cannot read.
func TestAutomaticKeyNamesItsPathWhenUnreadable(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "secret.key")
	if err := os.Mkdir(key, 0o700); err != nil { // exists, but is not a readable key file
		t.Fatal(err)
	}
	_, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_AUTO_SECRET_KEY": "1"}))
	if err == nil || !strings.Contains(err.Error(), "automatic key "+key) {
		t.Fatalf("the error names the automatic key path, got %v", err)
	}
}

// The Docker key instructions say how to put a saved key back readable by the
// image's user, still mode 0600.
func TestDockerKeyInstructionsNameTheImageUser(t *testing.T) {
	for _, page := range []string{"../../deploy/compose/README.md", "../../docs/reference/server-commands.md"} {
		text, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"65532:65532", "0600", "secret.key"} {
			if !strings.Contains(string(text), want) {
				t.Errorf("%s lacks %q", page, want)
			}
		}
	}
}
