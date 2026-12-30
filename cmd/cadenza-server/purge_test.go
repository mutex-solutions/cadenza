package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/media"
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

// uploaded stores a file in the file storage at dir, as a browser uploads it.
func uploaded(t *testing.T, dir string) {
	t.Helper()
	front := httptest.NewUnstartedServer(nil)
	defer front.Close()
	store, err := diskblob.New(diskblob.Config{Dir: dir, BaseURL: "http://" + front.Listener.Addr().String(), Secret: make([]byte, diskblob.MinSecretBytes)})
	if err != nil {
		t.Fatal(err)
	}
	front.Config.Handler = store.Handler()
	front.Start()
	body := "an uploaded file"
	sum := sha256.Sum256([]byte(body))
	up, err := store.PresignPut(t.Context(), "u_1", media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body)), Type: media.TypeOctetStream, Name: "a.bin"}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), up.Method, up.URL, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range up.Headers {
		req.Header.Set(k, v)
	}
	resp, err := front.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload: %s", resp.Status)
	}
}

// dataNames are the files and folders that the code itself names in the data
// folder ("server.json") and in the file storage in it ("blobs/sha256").
func dataNames(t *testing.T) []string {
	t.Helper()
	// Where a package has the data folder or the file storage in a variable.
	places := []struct{ dir, variables, under string }{
		{"../../internal/app", `(?:\w+\.)*(?:DataDir|dataDir|dir)`, ""},
		{".", `(?:\w+\.)*(?:DataDir|dataDir)`, ""},
		{"../../internal/infrastructure/backup", `(?:\w+\.)?(?:BlobDir|blobDir)`, "blobs/"},
		{"../../internal/infrastructure/blob/diskblob", `(?:s\.)?dir`, "blobs/"},
	}
	var names []string
	for _, p := range places {
		sources, err := filepath.Glob(p.dir + "/*.go")
		if err != nil || len(sources) == 0 {
			t.Fatalf("no code in %s: %v", p.dir, err)
		}
		var code strings.Builder
		for _, source := range sources {
			if strings.HasSuffix(source, "_test.go") {
				continue
			}
			text, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			code.Write(text)
		}
		for _, m := range regexp.MustCompile(`filepath\.Join\(`+p.variables+`, (?:"([^"]+)"|(?:app\.)?(\w+)\b[,)])`).FindAllStringSubmatch(code.String(), -1) {
			name := m[1]
			if name == "" {
				value := regexp.MustCompile(`\b` + m[2] + `\s*=\s*"([^"]+)"`).FindStringSubmatch(code.String())
				if value == nil {
					if p.dir == "." { // a constant of internal/app, which is looked at itself
						continue
					}
					t.Fatalf("%s names %s in the data folder, and this test can't tell what that is", p.dir, m[2])
				}
				name = value[1]
			}
			names = append(names, p.under+name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// A new file or folder of the server also goes into the list that --purge
// deletes by, whether or not another test makes the server write it.
func TestPurgeKnowsEveryNameInTheDataFolder(t *testing.T) {
	names := dataNames(t)
	for _, must := range []string{"blobs", "blobs/damaged-before-restore", "blobs/proofs", "blobs/sha256", "blobs/tmp", "console.key", "secret.key", "server.json", "setup-token"} {
		if !slices.Contains(names, must) {
			t.Errorf("this test does not find %s in the code any more: %q", must, names)
		}
	}
	_, list, _ := strings.Cut(scriptParts(t, "server_files"), "<<'LIST'\n")
	list, _, ok := strings.Cut(list, "\nLIST\n")
	if !ok {
		t.Fatal("install-server.sh has no list of the server's files")
	}
	known := regexp.MustCompile("^(" + strings.ReplaceAll(list, "\n", "|") + ")$")
	for _, name := range names {
		if name != "blobs" && !known.MatchString(name) { // --purge removes blobs itself once it is empty
			t.Errorf("the server keeps %s in the data folder, which server_files in install-server.sh lacks", name)
		}
	}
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
	put("cadenza.db.restoring-journal")
	put("cadenza.db.restore-not-finished")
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
	uploaded(t, filepath.Join(dir, "blobs"))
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
