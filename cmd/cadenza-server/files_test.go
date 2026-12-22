package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
)

// writeFile writes a signed .cadenza file with text only, from someone new.
func writeFile(t *testing.T, path string) {
	t.Helper()
	var b bytes.Buffer
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, 32))
	m := cadenzafile.Manifest{Artifact: cadenzafile.Artifact{Title: "Launch notes", Kind: "canvas", Version: 2}, Sender: cadenzafile.Sender{Name: "Mai Tran"}}
	none := func(context.Context, string) (io.ReadCloser, error) { return nil, os.ErrNotExist }
	if err := cadenzafile.Write(context.Background(), &b, m, cadenzafile.Content{Body: "Status page goes live the day before."}, key, none); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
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
	if err := run([]string{"open", file}); err == nil || !strings.Contains(err.Error(), "no owner yet") {
		t.Fatalf("before setup: %v", err)
	}
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(context.Background(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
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
