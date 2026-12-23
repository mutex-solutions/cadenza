package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
)

func TestRunCommands(t *testing.T) {
	consoleHome(t)
	if err := run([]string{"version"}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"help"}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"nope"}); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("unknown command: %v", err)
	}
	if err := run([]string{"owner"}); err == nil {
		t.Fatal("owner without a subcommand must fail")
	}
	// Each command's --help is help, not a usage error, even with a bad config.
	t.Setenv("CADENZA_PUBLIC_URL", "not a url")
	for _, cmd := range []string{"serve", "address", "backup", "restore", "owner", "export", "open", "health", "upgrade"} {
		if err := run([]string{cmd, "--help"}); err != nil {
			t.Fatalf("%s --help: %v", cmd, err)
		}
	}
	if err := run([]string{"serve"}); err == nil {
		t.Fatal("bad config must fail")
	}
}

// Backup and restore through the commands, on a trial server that ran once.
func TestBackupAndRestoreCommands(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	t.Setenv("CADENZA_DATA_DIR", src)
	for _, bad := range [][]string{{"backup"}, {"backup", "--x"}, {"restore"}, {"restore", "a", "b"}} {
		if err := run(bad); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: %v", bad, err)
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
	s.Close()
	if err := run([]string{"backup", out}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CADENZA_DATA_DIR", dst)
	if err := run([]string{"restore", out}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"restore", out}); err == nil {
		t.Fatal("a second restore into a full folder needs --force")
	}
	if err := run([]string{"restore", out, "--force"}); err != nil {
		t.Fatal(err)
	}
}

// Docker and services start the server without a command.
func TestRunWithoutACommandServes(t *testing.T) {
	t.Setenv("CADENZA_DATA_DIR", t.TempDir())
	t.Setenv("CADENZA_MODE", "neither")
	if err := run(nil); err == nil || !strings.Contains(err.Error(), "CADENZA_MODE") {
		t.Fatalf("want the settings read and refused, got %v", err)
	}
}
