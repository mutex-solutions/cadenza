package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestDownloadWindowsEndings(t *testing.T) {
	for name, want := range map[string]string{
		"note.txt.": "note.txt", "note.txt ": "note.txt", "note.txt . . ": "note.txt",
		"NUL. ": "_NUL", "aux.txt..": "_aux.txt", "COM1 ": "_COM1",
		". . ": "file", "...": "file", "   ": "file", " a .b ": " a .b",
	} {
		if got := downloadBase("windows", name); got != want {
			t.Errorf("Windows: %q became %q, want %q", name, got, want)
		}
		if got := downloadBase("linux", name); got != name {
			t.Errorf("Linux: %q became %q", name, got)
		}
	}
}

func TestDownloadNumbersAfterTrimmingWindowsEndings(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"note.txt", "note-2.txt"} {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte("old"), 0600))
	}
	srv := fileServer(t, map[string]string{"/note": "new"})
	a := &App{Cwd: dir, HTTP: http.DefaultClient}
	for _, name := range []string{"note.txt. ", "note.txt "} {
		got, err := a.download(t.Context(), srv.URL+"/note", dir, downloadBase("windows", name), "")
		must(t, err)
		if got.path != "note-3.txt" {
			t.Errorf("%q saved as %q, want note-3.txt", name, got.path)
		}
	}
}

func TestOpenReportsSavedFileNames(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET "+openPath, spec.ArtifactContent{Artifact: spec.ArtifactEntry{ID: openID, Access: spec.AccessRead},
		Version: 1, Posts: []spec.PostView{{ID: "p_1", Seq: 1, Attachments: []spec.AttachmentView{
			{File: &media.FileRef{SHA256: shaA, Name: "note.txt."}},
			{Index: 1, File: &media.FileRef{SHA256: shaB, Name: "note.txt "}},
		}}}})
	for body, sha := range map[string]string{bytesA: shaA, bytesB: shaB} {
		f.answer("GET /api/v1/files/"+sha, spec.FileURL{URL: f.srv.URL + "/blob/" + sha})
		f.handle("GET /blob/"+sha, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	}
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	r := f.run("", "open", openID)
	var got opened
	must(t, json.Unmarshal(r.out.Bytes(), &got))
	if r.code != spec.ExitOK || len(got.Files) != 2 {
		t.Fatalf("exit %d, files %v: %s", r.code, got.Files, r.errOut.String())
	}
	want := map[string]string{"note.txt.": bytesA, "note.txt ": bytesB}
	if runtime.GOOS == "windows" {
		// postFiles sorts the space before the dot.
		want = map[string]string{"note.txt": bytesB, "note-2.txt": bytesA}
	}
	for _, path := range got.Files {
		name := filepath.Base(path)
		b, err := os.ReadFile(filepath.Join(r.cwd, path))
		if err != nil || string(b) != want[name] {
			t.Errorf("%q: %q, %v; expected files %v", path, b, err, want)
		}
		delete(want, name)
	}
}
