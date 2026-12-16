package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func fileServer(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A server's response id is one folder name under .cadenza/responses; an id
// that escapes it is refused before any file is written.
func TestResponseFilesRejectUnsafeIDs(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "work")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	srv := fileServer(t, map[string]string{"/file": "content"})
	a := &App{Cwd: cwd, HTTP: http.DefaultClient}
	for _, id := range []string{"../../..", "..", "a/b", `a\b`, "", "r.with.dot"} {
		r := &spec.Response{ID: id, Files: []spec.ResponseFile{{FileRef: media.FileRef{Name: ".bashrc"}, URL: srv.URL + "/file"}}}
		if err := a.saveResponseFiles(context.Background(), r); err == nil {
			t.Errorf("id %q was accepted", id)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".bashrc")); !os.IsNotExist(err) {
		t.Fatalf("the traversal wrote outside .cadenza: %v", err)
	}
	r := &spec.Response{ID: "r_ok", Files: []spec.ResponseFile{{FileRef: media.FileRef{Name: "a.txt"}, URL: srv.URL + "/file"}}}
	if err := a.saveResponseFiles(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(cwd, ".cadenza", "responses", "r_ok", "a.txt"))
	if err != nil || string(got) != "content" || r.Files[0].URL != "" || r.Files[0].Path == "" {
		t.Fatalf("valid save: %q %v %+v", got, err, r.Files[0])
	}
}

// Two files with the same name in one response keep separate paths and
// contents instead of the second overwriting the first.
func TestResponseFilesKeepSameNamesApart(t *testing.T) {
	cwd := t.TempDir()
	srv := fileServer(t, map[string]string{"/one": "first", "/two": "second"})
	a := &App{Cwd: cwd, HTTP: http.DefaultClient}
	r := &spec.Response{ID: "r_1", Files: []spec.ResponseFile{
		{FileRef: media.FileRef{Name: "shot.png"}, URL: srv.URL + "/one"},
		{FileRef: media.FileRef{Name: "shot.png"}, URL: srv.URL + "/two"},
	}}
	if err := a.saveResponseFiles(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	p1, p2 := r.Files[0].Path, r.Files[1].Path
	if p1 == "" || p2 == "" || p1 == p2 {
		t.Fatalf("same-named files share a path: %q %q", p1, p2)
	}
	for i, want := range []string{"first", "second"} {
		got, err := os.ReadFile(filepath.Join(cwd, r.Files[i].Path))
		if err != nil || string(got) != want {
			t.Fatalf("file %d (%s): %q %v, want %q", i, r.Files[i].Path, got, err, want)
		}
	}
	if !strings.HasSuffix(p2, "-2.png") {
		t.Fatalf("second duplicate name = %q", filepath.Base(p2))
	}
}
