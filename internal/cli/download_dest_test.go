package cli

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

func TestDownloadKeepsEarlierName(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"note.txt", "note-2.txt"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	tmp := filepath.Join(dir, "incoming")
	if err := os.WriteFile(tmp, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	dst, err := downloadDest(dir, "note.txt", tmp, 1)
	name := filepath.Base(dst.path)
	if err != nil || name != "note-3.txt" || dst.path != filepath.Join(dir, name) {
		t.Fatalf("got %s: %v", name, err)
	}
}

func TestDownloadsKeepBothContents(t *testing.T) {
	cwd := t.TempDir()
	dir := filepath.Join(cwd, ".cadenza", "artifacts", "a_1")
	srv := fileServer(t, map[string]string{"/first": "first", "/second": "second"})
	a := &App{Cwd: cwd, HTTP: http.DefaultClient}
	for _, part := range []string{"first", "second"} {
		if _, err := a.download(t.Context(), srv.URL+"/"+part, dir, "note.txt", ""); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{"note.txt": "first", "note-2.txt": "second"} {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestDownloadReusesMatchingContents(t *testing.T) {
	dir := t.TempDir()
	var body string
	a := &App{Cwd: dir, HTTP: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	const link = "https://files.test/note"
	save := func(content, want string) {
		t.Helper()
		body = content
		got, err := a.download(t.Context(), link, dir, "note.txt", "")
		if err != nil || got.path != want {
			t.Errorf("got %q, %v; want %q", got.path, err, want)
		}
	}
	save("one", "note.txt")
	save("one", "note.txt")
	save("two", "note-2.txt")
	save("two", "note-2.txt")
	if err := os.Rename(filepath.Join(dir, "note-2.txt"), filepath.Join(dir, "note-17.txt")); err != nil {
		t.Fatal(err)
	}
	save("two", "note-17.txt")
	save("new", "note-2.txt")
	if err := os.Remove(filepath.Join(dir, "note.txt")); err != nil {
		t.Fatal(err)
	}
	save("two", "note-17.txt")
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Errorf("unexpected files: %v, %v", entries, err)
	}
	body = "<html>saved</html>"
	save(body, "note.txt")
	c := client{a: a, server: "https://files.test"}
	if _, err := c.downloadFile(t.Context(), media.FileRef{SHA256: shaA}, link, dir, "note.txt"); err == nil {
		t.Error("accepted unexpected page")
	}
	if got, err := os.ReadFile(filepath.Join(dir, "note.txt")); err != nil || string(got) != body {
		t.Errorf("lost earlier page: %q, %v", got, err)
	}
}

func TestConcurrentDownloadsKeepDifferentBytes(t *testing.T) {
	dir := t.TempDir()
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, content := range []string{"one", "two"} {
		tmp := filepath.Join(dir, content)
		if err := os.WriteFile(tmp, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			<-start
			dst, err := downloadDest(dir, "note.txt", tmp, 3)
			if err != nil {
				t.Error(err)
				return
			}
			if got, err := os.ReadFile(dst.path); err != nil || string(got) != content {
				t.Errorf("got %q, %v; want %q", got, err, content)
			}
		})
	}
	close(start)
	wg.Wait()
	for _, name := range []string{"note.txt", "note-2.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
}
