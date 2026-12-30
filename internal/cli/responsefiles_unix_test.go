//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestRemovalWarningIndentsThePathAndError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can remove files in a read-only folder")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "first\nsecond.txt")
	if err := os.WriteFile(path, []byte("answer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // a read-only folder for the test
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // restore the folder for TempDir cleanup
			t.Error(err)
		}
	})
	var warning strings.Builder
	a := App{Stderr: &warning}
	f := spec.ResponseFile{Path: path}
	f.SHA256 = hashOf(path)
	a.removeSaved([]spec.ResponseFile{f})
	if got := warning.String(); !strings.HasPrefix(got, "cadenza: could not remove ") || strings.Count(got, "first\n    second.txt") != 2 {
		t.Errorf("want both copies of the path indented, got %q", got)
	}
}
