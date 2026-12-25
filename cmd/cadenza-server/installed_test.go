// Console commands must find the installed server without creating another one.
package main

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
)

func consoleHome(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, key := range []string{"XDG_CONFIG_HOME", "CADENZA_CONFIG_DIR", "CADENZA_DATABASE", "CADENZA_DATA_DIR", "CADENZA_ADDR", "CADENZA_LOG_LEVEL"} {
		t.Setenv(key, "")
	}
	dir := filepath.Join(home, ".config", "cadenza-server")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "env")
}

func TestInstalledConsole(t *testing.T) {
	path := consoleHome(t)
	data := filepath.Join(t.TempDir(), "server data")
	settings := "# service\nCADENZA_DATA_DIR='" + data + "'\nCADENZA_ADDR=\":24321\"\nCADENZA_LOG_LEVEL=debug\n"
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig("owner")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DataDir != data || cfg.Addr != ":24321" || cfg.LogLevel != "debug" {
		t.Fatal("console missed the service settings")
	}
	s, err := app.New(t.Context(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(t.Context(), "initial test password"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := resetPassword(cfg, []string{"reset-password"}, strings.NewReader("new test password\n")); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"backup", "installed.tar.gz"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("data"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("console touched ./data: %v", err)
	}
	t.Setenv("CADENZA_DATA_DIR", t.TempDir())
	if err := run([]string{"backup", "override.tar.gz"}); err == nil {
		t.Fatal("ignored explicit data directory")
	}
}

func TestCLIConfigDirDoesNotHideTheInstalledSettings(t *testing.T) {
	path := consoleHome(t)
	if err := os.WriteFile(path, []byte("CADENZA_DATA_DIR='/server'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CADENZA_CONFIG_DIR", t.TempDir())
	if cfg, err := loadConfig("backup"); err != nil || cfg.DataDir != "/server" {
		t.Errorf("used %q, %v", cfg.DataDir, err)
	}
}

func TestResetDoesNotCreateDatabase(t *testing.T) {
	consoleHome(t)
	cfg, err := loadConfig("owner")
	if err != nil {
		t.Fatal(err)
	}
	err = resetPassword(cfg, []string{"reset-password"}, strings.NewReader("a long test password\n"))
	if err == nil || !strings.Contains(err.Error(), "CADENZA_DATA_DIR") {
		t.Errorf("missing database: %v", err)
	}
	if _, err := os.Stat("data"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reset created ./data: %v", err)
	}
}

// The command is refused while the server runs, so its help says to stop it before someone tries.
func TestResetHelpSaysToStopTheServer(t *testing.T) {
	line := regexp.MustCompile(`(?m)^.*owner reset-password.*$`).FindString(usage)
	for name, help := range map[string]string{"cadenza-server --help": line, "cadenza-server owner --help": commandHelp["owner"]} {
		if !strings.Contains(strings.ToLower(help), "stop the server first") {
			t.Errorf("%s doesn't say to stop the server first:\n%s", name, help)
		}
	}
}

func TestResetNeedsAnOwner(t *testing.T) {
	consoleHome(t)
	cfg, err := loadConfig("owner")
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(t.Context(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	err = resetPassword(cfg, []string{"reset-password"}, strings.NewReader("a long test password\n"))
	if err == nil || !strings.Contains(err.Error(), "no owner yet") {
		t.Errorf("reset before setup: %v", err)
	}
}

func TestConsoleSettingsPrecedence(t *testing.T) {
	consoleHome(t)
	dir := t.TempDir()
	t.Setenv("CADENZA_CONFIG_DIR", dir)
	t.Setenv("CADENZA_ADDR", ":8888")
	path := filepath.Join(dir, "env")
	if err := os.WriteFile(path, []byte("CADENZA_DATA_DIR='/server'\nCADENZA_ADDR=:9999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"address", "backup", "restore", "device", "health", "owner", "export", "open"} {
		cfg, err := loadConfig(cmd)
		if err != nil || cfg.DataDir != "/server" || cfg.Addr != ":8888" {
			t.Errorf("%s did not use the installed data and explicit port: %v", cmd, err)
		}
	}
	if cfg, err := loadConfig("serve"); err != nil || cfg.DataDir != "./data" {
		t.Errorf("serve picked up the installed data: %v", err)
	}
	if err := os.WriteFile(path, []byte("CADENZA_DATA_DIR='unterminated"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig("restore"); err == nil || strings.Contains(err.Error(), "unterminated") {
		t.Fatal("did not reject a malformed setting privately")
	}
	if err := os.Mkdir("data", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("data/cadenza.db", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg, err := loadConfig("backup"); err != nil || cfg.DataDir != "./data" {
		t.Errorf("ignored the local database: %v", err)
	}
}

// A relative data folder in the settings is the one the service uses,
// wherever the command runs; without a service there is no telling which.
func TestRelativeDataIsTheServices(t *testing.T) {
	path := consoleHome(t)
	settings := "CADENZA_DATA_DIR='my data'\nCADENZA_DATABASE='sqlite:db/cadenza.db'\n"
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig("backup"); err == nil || !strings.Contains(err.Error(), "write the full path") {
		t.Fatalf("opened a relative folder with no service: %v", err)
	}
	home := os.Getenv("HOME")
	unit := serviceFile(runtime.GOOS, home)
	if err := os.MkdirAll(filepath.Dir(unit), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	base, err := serviceDir(runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		t.Chdir(t.TempDir())
		cfg, err := loadConfig("backup")
		if err != nil {
			t.Fatal(err)
		}
		if cfg.DataDir != filepath.Join(base, "my data") || cfg.Database != "sqlite:"+filepath.Join(base, "db", "cadenza.db") {
			t.Fatalf("opens %q and %q", cfg.DataDir, cfg.Database)
		}
	}
}

func TestServiceDir(t *testing.T) {
	consoleHome(t)
	home := os.Getenv("HOME")
	for goos, want := range map[string]string{"linux": home, "darwin": "/"} {
		if dir, err := serviceDir(goos); err != nil || dir != "" {
			t.Fatalf("%s without a service: %q, %v", goos, dir, err)
		}
		file := serviceFile(goos, home)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if dir, err := serviceDir(goos); err != nil || dir != want {
			t.Fatalf("%s: %q, %v; want %q", goos, dir, err, want)
		}
	}
}
