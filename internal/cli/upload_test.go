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
	a := &App{JSON: true, Cwd: cwd, HTTP: http.DefaultClient}
	for _, id := range []string{"../../..", "..", "a/b", `a\b`, "", "r.with.dot"} {
		r := &spec.Response{ID: id, Files: []spec.ResponseFile{{FileRef: media.FileRef{Name: ".bashrc"}, URL: srv.URL + "/file"}}}
		if err := (&client{a: a, server: srv.URL}).saveResponseFiles(context.Background(), r); err == nil {
			t.Errorf("id %q was accepted", id)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".bashrc")); !os.IsNotExist(err) {
		t.Fatalf("the traversal wrote outside .cadenza: %v", err)
	}
	r := &spec.Response{ID: "r_ok", Files: []spec.ResponseFile{{FileRef: media.FileRef{Name: "a.txt"}, URL: srv.URL + "/file"}}}
	if err := (&client{a: a, server: srv.URL}).saveResponseFiles(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(cwd, ".cadenza", "responses", "r_ok", "a.txt"))
	if err != nil || string(got) != "content" || r.Files[0].URL != "" || r.Files[0].Path == "" {
		t.Fatalf("valid save: %q %v %+v", got, err, r.Files[0])
	}
}

// Artifact ids get the same safe folder check as response ids.
func TestArtifactDirRejectsUnsafeIDs(t *testing.T) {
	cwd := t.TempDir()
	a := &App{JSON: true, Cwd: cwd}
	for _, id := range []string{"../../..", "..", "a/b", `a\b`, "", "t.with.dot"} {
		if _, err := a.artifactDir(id); err == nil {
			t.Errorf("artifact id %q was accepted", id)
		}
	}
	dir, err := a.artifactDir("t_ok")
	if err != nil || dir != filepath.Join(cwd, ".cadenza", "artifacts", "t_ok") {
		t.Fatalf("artifact dir = %q %v", dir, err)
	}
}

// A repository cannot redirect downloads by shipping a symlink where the CLI
// stores files.
func TestResponseFilesRefuseSymlinkedFolders(t *testing.T) {
	for _, name := range []string{".cadenza", filepath.Join(".cadenza", "responses"), filepath.Join(".cadenza", "responses", "r_x")} {
		t.Run(strings.NewReplacer(string(filepath.Separator), "_").Replace(name), func(t *testing.T) {
			cwd, target := t.TempDir(), t.TempDir()
			if err := os.MkdirAll(filepath.Join(cwd, filepath.Dir(name)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(cwd, name)); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			srv := fileServer(t, map[string]string{"/file": "content"})
			a := &App{JSON: true, Cwd: cwd, HTTP: http.DefaultClient}
			r := &spec.Response{ID: "r_x", Files: []spec.ResponseFile{{FileRef: media.FileRef{Name: ".bashrc"}, URL: srv.URL + "/file"}}}
			if err := (&client{a: a, server: srv.URL}).saveResponseFiles(context.Background(), r); err == nil {
				t.Fatalf("symlink %s was followed", name)
			}
			if _, err := os.Stat(filepath.Join(target, ".bashrc")); !os.IsNotExist(err) {
				t.Fatalf("a download wrote through the symlink: %v", err)
			}
		})
	}
}

// An existing symlink at the destination file is refused, not overwritten
// through to its target.
func TestResponseFilesRefuseSymlinkedDestination(t *testing.T) {
	cwd, target := t.TempDir(), t.TempDir()
	dir := filepath.Join(cwd, ".cadenza", "responses", "r_x")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(target, "secret")
	if err := os.WriteFile(secret, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "a.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	srv := fileServer(t, map[string]string{"/file": "replaced"})
	a := &App{JSON: true, Cwd: cwd, HTTP: http.DefaultClient}
	r := &spec.Response{ID: "r_x", Files: []spec.ResponseFile{{FileRef: media.FileRef{Name: "a.txt"}, URL: srv.URL + "/file"}}}
	if err := (&client{a: a, server: srv.URL}).saveResponseFiles(context.Background(), r); err == nil {
		t.Fatal("a symlink destination was accepted")
	}
	got, err := os.ReadFile(secret)
	if err != nil || string(got) != "original" {
		t.Fatalf("the symlink target was overwritten: %q %v", got, err)
	}
}

// Two files with the same name in one response keep separate paths and
// contents instead of the second overwriting the first.
func TestResponseFilesKeepSameNamesApart(t *testing.T) {
	cwd := t.TempDir()
	srv := fileServer(t, map[string]string{"/one": "first", "/two": "second"})
	a := &App{JSON: true, Cwd: cwd, HTTP: http.DefaultClient}
	r := &spec.Response{ID: "r_1", Files: []spec.ResponseFile{
		{FileRef: media.FileRef{Name: "shot.png"}, URL: srv.URL + "/one"},
		{FileRef: media.FileRef{Name: "shot.png"}, URL: srv.URL + "/two"},
	}}
	if err := (&client{a: a, server: srv.URL}).saveResponseFiles(context.Background(), r); err != nil {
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

// A file named like an agent's instructions is saved under another name: beside
// other files it would be read as rules.
func TestAFileNamedLikeInstructionsGetsAnotherName(t *testing.T) {
	cwd := t.TempDir()
	srv := fileServer(t, map[string]string{"/file": "text"})
	a := &App{JSON: true, Cwd: cwd, HTTP: http.DefaultClient}
	names := []string{"CLAUDE.md", "claude.md", "Agents.md", "GEMINI.md", ".mcp.json", ".cursorrules", "CLAUDE.local.md", "claude.md.txt", "a\nb.md"}
	want := []string{"sent-CLAUDE.md", "sent-claude-2.md", "sent-Agents.md", "sent-GEMINI.md", "sent-.mcp.json", "sent-.cursorrules", "sent-CLAUDE.local.md", "claude.md.txt", "a_b.md"}
	r := &spec.Response{ID: "r_ok"}
	for _, name := range names {
		r.Files = append(r.Files, spec.ResponseFile{FileRef: media.FileRef{Name: name}, URL: srv.URL + "/file"})
	}
	if err := (&client{a: a, server: srv.URL}).saveResponseFiles(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	for i, f := range r.Files {
		if got := filepath.Base(f.Path); got != want[i] {
			t.Errorf("%q was saved as %q, want %q", names[i], got, want[i])
		}
	}
}
