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

func TestRunCommands(t *testing.T) {
	consoleHome(t)
	if err := run([]string{"version"}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"help"}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"update-check"}); err != nil {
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
	for _, cmd := range []string{"serve", "address", "backup", "restore", "open-links", "host-copies", "owner", "export", "open", "health", "upgrade"} {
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

// A word serve or health doesn't know is refused, not ignored.
func TestServeRefusesUnknownWords(t *testing.T) {
	consoleHome(t)
	t.Setenv("CADENZA_MODE", "neither") // so no server starts if they are ignored
	for _, args := range [][]string{{"serve", "--port", "8080"}, {"serve", "now"}, {"health", "x"}} {
		err := run(args)
		if err == nil || !strings.Contains(err.Error(), args[0]+" takes no arguments") || !strings.Contains(err.Error(), "usage: ") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// Where no server is, a console command says so and leaves no data folder.
func TestConsoleCommandsMakeNoDataFolder(t *testing.T) {
	consoleHome(t)
	dir := filepath.Join(t.TempDir(), "data")
	t.Setenv("CADENZA_DATA_DIR", dir)
	file := filepath.Join(t.TempDir(), "x.cadenza")
	for _, args := range [][]string{{"backup", file}, {"export", "t_1", file}, {"open", file}} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), "CADENZA_DATA_DIR") {
			t.Errorf("%v: %v", args, err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("%v made the data folder: %v", args, err)
		}
	}
}

// A console command prints its answer without the start-up log; the server
// logs as before, and CADENZA_LOG_LEVEL counts for both.
func TestConsoleCommandsAreQuiet(t *testing.T) {
	consoleHome(t)
	for _, c := range []struct{ cmd, set, want string }{{"export", "", "warn"}, {"serve", "", "info"}, {"export", "debug", "debug"}} {
		t.Setenv("CADENZA_LOG_LEVEL", c.set)
		cfg, err := loadConfig(c.cmd)
		if err != nil || cfg.LogLevel != c.want {
			t.Errorf("%s with %q: level %q, %v; want %q", c.cmd, c.set, cfg.LogLevel, err, c.want)
		}
	}
}

func TestInstallMethod(t *testing.T) {
	for _, c := range []struct {
		exe       string
		container bool
		want      string
	}{
		{"/home/me/.local/bin/cadenza-server", false, "binary"},
		{"/opt/homebrew/Cellar/cadenza-server/0.4.0/bin/cadenza-server", false, "homebrew"},
		{"/home/linuxbrew/.linuxbrew/Cellar/cadenza-server/0.4.0/bin/cadenza-server", false, "homebrew"},
		{"/nix/store/abc-cadenza/bin/cadenza-server", false, "unknown"},
		{"/cadenza-server", true, "unknown"},
		{"", false, "unknown"},
	} {
		if got := installMethod(c.exe, c.container); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

// A command told to stop learns it from its context, so it can clean up.
func TestACommandToldToStopEndsItsContext(t *testing.T) {
	ctx, stop := untilStopped()
	defer stop()
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := self.Signal(os.Interrupt); err != nil {
		t.Skipf("this system can't send itself an interrupt: %v", err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("still running after the interrupt")
	}
}

func TestRestoreNamesAnUnfinishedBackup(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "last.tar.gz")
	if err := os.WriteFile(file, []byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 3}, 0o600); err != nil {
		t.Fatal(err)
	}
	err := runRestore(app.Config{DataDir: dir}, []string{file})
	if err == nil || !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "complete copy") {
		t.Errorf("no advice: %v", err)
	}
}
