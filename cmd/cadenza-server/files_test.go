package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// writeFile writes a signed .cadenza file with text only, from someone new.
func writeFile(t *testing.T, path string) {
	t.Helper()
	var b bytes.Buffer
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, 32))
	m := cadenzafile.Manifest{Artifact: cadenzafile.Artifact{ID: "t_sender", Title: "Launch notes", Kind: "canvas", Version: 2}, Sender: cadenzafile.Sender{Name: "Mai Tran"}}
	none := func(context.Context, string) (io.ReadCloser, error) { return nil, os.ErrNotExist }
	if err := cadenzafile.Write(context.Background(), &b, m, cadenzafile.Content{Body: "Status page goes live the day before."}, key, none); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// printed is the JSON a command prints.
func printed(t *testing.T, args ...string) map[string]any {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = f
	err = run(args)
	os.Stdout = stdout
	f.Close()
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%v printed %q", args, b)
	}
	return v
}

func TestExportAndOpenCommands(t *testing.T) {
	t.Setenv("CADENZA_DATA_DIR", t.TempDir())
	for _, bad := range [][]string{{"export"}, {"export", "t_1"}, {"export", "t_1", "f", "--x"}, {"open"}, {"open", "a", "b"}, {"open", "--x"}} {
		if err := run(bad); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: %v", bad, err)
		}
	}
	file := filepath.Join(t.TempDir(), "notes.cadenza")
	writeFile(t, file)
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(context.Background(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := run([]string{"open", file}); err == nil || !strings.Contains(err.Error(), "no owner yet") {
		t.Fatalf("before setup: %v", err)
	}
	if s, err = app.New(context.Background(), cfg, "test", slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(context.Background(), "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := run([]string{"open", file}); err != nil {
		t.Fatalf("from someone new, shown: %v", err)
	}
	if err := run([]string{"open", file, "--accept"}); err != nil {
		t.Fatalf("accepted: %v", err)
	}
	openAgain(t, file)
	exportMissing(t)
}

// openAgain opens a file the owner already has.
func openAgain(t *testing.T, file string) {
	t.Helper()
	have := printed(t, "open", file)
	if have["status"] != spec.OpenFileHaveIt || have["artifact_id"] == "" || !strings.Contains(have["note"].(string), "--again") {
		t.Fatalf("a second time: %v", have)
	}
	if again := printed(t, "open", file, "--again"); again["status"] != spec.OpenFileOpened || again["artifact_id"] == have["artifact_id"] {
		t.Fatalf("--again: %v", again)
	}
}

// exportMissing fails to export and leaves no file, or the one that was there.
func exportMissing(t *testing.T) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "x.cadenza")
	if err := run([]string{"export", "t_missing", out, "--name", "Alex"}); err == nil {
		t.Fatal("exported a missing artifact")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a failed export leaves no file: %v", err)
	}
	if err := os.WriteFile(out, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"export", "t_missing", out}); err == nil {
		t.Fatal("exported a missing artifact")
	}
	wantFile(t, out, "precious")
}

// export and open are refused while the server runs, and the help and the reference say so before someone tries.
func TestExportAndOpenNeedTheServerStopped(t *testing.T) {
	t.Setenv("CADENZA_DATA_DIR", t.TempDir())
	doc, err := os.ReadFile("../../docs/reference/server-commands.md")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(context.Background(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	file := filepath.Join(t.TempDir(), "notes.cadenza")
	writeFile(t, file)
	for name, args := range map[string][]string{"export": {"export", "t_1", file}, "open": {"open", file}} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), "another Cadenza server is using this database") {
			t.Errorf("%s while the server runs: %v", name, err)
		}
		_, row, _ := strings.Cut(string(doc), "| `cadenza-server "+name+" <")
		row, _, _ = strings.Cut(row, "\n")
		_, line, _ := strings.Cut(usage, "\n  cadenza-server "+name+" <")
		line, _, _ = strings.Cut(line, "\n  cadenza-server ")
		for source, text := range map[string]string{"docs": row, "usage": line, "--help": commandHelp[name]} {
			if !strings.Contains(strings.ToLower(strings.Join(strings.Fields(text), " ")), "stop the server first") {
				t.Errorf("%s doesn't say to stop the server before %s:\n%s", source, name, text)
			}
		}
	}
}
