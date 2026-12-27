package main

import (
	"context"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// scriptParts are the named functions of install-server.sh; one it does not
// have is left out.
func scriptParts(t *testing.T, names ...string) string {
	t.Helper()
	text, err := os.ReadFile("../../install-server.sh")
	if err != nil {
		t.Fatal(err)
	}
	var parts strings.Builder
	for _, name := range names {
		parts.WriteString(regexp.MustCompile(`(?ms)^`+name+`\(\) \{.*?(\}$|^\}$)`).FindString(string(text)) + "\n")
	}
	return parts.String()
}

// TestServeForPurge is no test: TestPurgeDeletesWhatTheServerWrites runs it as
// a server in a process of its own, which it can end without a goodbye.
func TestServeForPurge(t *testing.T) {
	if os.Getenv("CADENZA_TEST_SERVE") != "1" {
		t.Skip("run by TestPurgeDeletesWhatTheServerWrites")
	}
	if err := run([]string{"serve"}); err != nil {
		t.Fatal(err)
	}
}

// startAndKill runs a server on the settings in the environment until it
// answers, and ends it with everything it had open.
func startAndKill(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServeForPurge$") //nolint:gosec // this test itself
	cmd.Env = append(os.Environ(), "CADENZA_TEST_SERVE=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for ctx.Err() == nil && run([]string{"health"}) != nil {
		time.Sleep(20 * time.Millisecond)
	}
	timedOut := ctx.Err()
	_ = cmd.Process.Kill()
	said, _ := io.ReadAll(out)
	_ = cmd.Wait()
	if timedOut != nil {
		t.Fatalf("the server did not answer: %s", said)
	}
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

// install-server.sh --uninstall --purge deletes by a list of names. A server
// that ran, was killed, backed up and restored twice leaves nothing that the
// list lacks, and nothing of anybody else's is on it.
func TestPurgeDeletesWhatTheServerWrites(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install-server.sh is for Linux and macOS")
	}
	dir := t.TempDir()
	put := func(name string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CADENZA_DATA_DIR", dir)
	t.Setenv("CADENZA_DATABASE", "")
	t.Setenv("CADENZA_ADDR", "")
	t.Setenv("CADENZA_AUTO_SECRET_KEY", "1")
	t.Setenv("CADENZA_DISCOVERY", "off")
	t.Setenv("CADENZA_UPDATE_CHECK", "off")
	startAndKill(t)
	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	printed(t, "backup", archive)
	for range 2 {
		startAndKill(t)
		put("blobs/sha256/ab/damaged")
		printed(t, "restore", archive, "--force")
	}
	startAndKill(t)

	wrote := filesIn(t, dir)
	for _, must := range []string{"cadenza.db", "cadenza.db-wal", "cadenza.db.lock", "cadenza.db.before-restore", "cadenza.db.before-restore.1",
		"secret.key", "server.json", "console.key", "setup-token", "blobs/damaged-before-restore/ab/damaged"} {
		if !slices.Contains(wrote, must) {
			t.Errorf("the server did not write %s, so this test does not show that it goes: %v", must, wrote)
		}
	}
	// What a start, a backup or a restore that is cut off leaves.
	put("console.key.tmp")
	put("cadenza.db.restoring")
	put("cadenza.db-journal")
	for _, source := range []string{"create.go", "restore.go"} {
		text, err := os.ReadFile("../../internal/infrastructure/backup/" + source)
		if err != nil {
			t.Fatal(err)
		}
		pattern := regexp.MustCompile(`MkdirTemp\(t\.WorkDir, "([^"]+)"\)`).FindStringSubmatch(string(text))
		if pattern == nil {
			t.Fatalf("%s makes no work folder in the data folder any more", source)
		}
		work, err := os.MkdirTemp(dir, pattern[1])
		if err != nil {
			t.Fatal(err)
		}
		put(filepath.Base(work) + "/database")
	}
	mine := []string{".cadenza-backup-notes", "backup.tar.gz", "blobs/readme", "cadenza.db.before-restore.1.gz", "notes.txt", "secret.key.old"}
	for _, name := range mine {
		put(name)
	}
	script := "set -eu\n" + scriptParts(t, "server_files", "data_here", "delete_data") + "dir=$1\ndelete_data\n"
	if out, err := exec.CommandContext(t.Context(), "sh", "-c", script, "sh", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if left := filesIn(t, dir); !slices.Equal(left, mine) {
		t.Errorf("--purge leaves %q, and only %q are not the server's: complete server_files in install-server.sh", left, mine)
	}
}
