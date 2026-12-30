package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Windows drops dots and spaces at the end of a file name, and what follows a
// colon names a part of the same file.
func TestAFileNamedLikeInstructionsIsSavedUnderAnotherName(t *testing.T) {
	for name, renamed := range map[string]bool{
		"CLAUDE.md": true, "CLAUDE.md.": true, "CLAUDE.md ": true, "AGENTS.md. .": true, "claude.md::$DATA": true,
		"claude.md :x": true, ".mcp.json.": true,
		"notes.md": false, "notes.md.": false, "my CLAUDE.md": false, "a: CLAUDE.md": false, "...": false,
	} {
		want := name
		if renamed {
			want = "sent-" + name
		}
		if got := uniqueName(name, map[string]int{}); got != want {
			t.Errorf("%q is saved as %q, want %q", name, got, want)
		}
	}
	// Read as a drive, "a:" would leave the name of an agent's instructions.
	if got := downloadBase("windows", uniqueName("a:CLAUDE.md", map[string]int{})); got != "a_CLAUDE.md" {
		t.Errorf("saved as %q", got)
	}
	used := map[string]int{}
	if uniqueName("CLAUDE.md.", used); !strings.HasPrefix(uniqueName("CLAUDE.md.", used), "sent-") {
		t.Error("a second one is saved as an agent's instructions")
	}
}

// A file from another system may have a name that Windows can't give one: it is
// saved under the nearest name it can have.
func TestAFileIsSavedUnderANameTheSystemTakes(t *testing.T) {
	for name, want := range map[string]string{
		"report: v2?.pdf": "report_ v2_.pdf", `a<b>c"d|e*.txt`: "a_b_c_d_e_.txt", "sent-claude.md::$DATA": "sent-claude.md__$DATA",
		"nul": "_nul", "Aux.md": "_Aux.md", "com1 .txt": "_com1 .txt", "CON:x": "_CON_x", "LPT9.a.b": "_LPT9.a.b",
		"console.txt": "console.txt", "com10.txt": "com10.txt", "Báo cáo (1).pdf": "Báo cáo (1).pdf", `C:\x\y.txt`: "y.txt", "..": "file",
	} {
		if got := downloadBase("windows", name); got != want {
			t.Errorf("%q is saved as %q on Windows, want %q", name, got, want)
		}
	}
	for _, name := range []string{"report: v2?.pdf", "nul", "a: b"} {
		if got := downloadBase("linux", name); got != name {
			t.Errorf("%q is saved as %q on Linux", name, got)
		}
	}
	// On this system, all the way to the file.
	dir := t.TempDir()
	srv := fileServer(t, map[string]string{"/one": "first", "/two": "second", "/three": "third"})
	a := &App{Cwd: dir, HTTP: http.DefaultClient}
	r := &spec.Response{ID: "r_1", Files: []spec.ResponseFile{
		{FileRef: media.FileRef{Name: "report: v2.txt"}, URL: srv.URL + "/one"},
		{FileRef: media.FileRef{Name: "report? v2.txt"}, URL: srv.URL + "/two"},
		{FileRef: media.FileRef{Name: "aux.txt"}, URL: srv.URL + "/three"},
	}}
	must(t, (&client{a: a, server: srv.URL}).saveResponseFiles(t.Context(), r))
	for i, want := range []string{"first", "second", "third"} {
		if b, err := os.ReadFile(filepath.Join(dir, r.Files[i].Path)); err != nil || string(b) != want {
			t.Errorf("%s: %q, %v, want %q", r.Files[i].Path, b, err, want)
		}
	}
	if saved, err := os.ReadDir(filepath.Join(dir, ".cadenza", "responses", "r_1")); err != nil || len(saved) != 3 {
		t.Errorf("saved %v, %v", saved, err)
	}
}
