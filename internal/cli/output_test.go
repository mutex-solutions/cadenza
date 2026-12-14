package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestWithWarnings(t *testing.T) {
	out := spec.ShowOutput{URL: "https://x/t/1"}
	if v, err := withWarnings(out, nil); err != nil || v != any(out) {
		t.Fatalf("no warnings: want the value unchanged, got %v, %v", v, err)
	}
	v, err := withWarnings(out, []string{"a.png: resized"})
	if err != nil {
		t.Fatal(err)
	}
	m, ok := v.(map[string]any)
	if !ok || m["url"] != "https://x/t/1" || len(m["warnings"].([]string)) != 1 {
		t.Fatalf("want the object with warnings added, got %#v", v)
	}
	for _, notObject := range []any{[]int{1}, "text", nil} {
		if _, err := withWarnings(notObject, []string{"w"}); err == nil || !strings.Contains(err.Error(), "would be lost") {
			t.Errorf("%#v: want an error rather than dropping the warning, got %v", notObject, err)
		}
	}
	if _, err := withWarnings(make(chan int), []string{"w"}); err == nil {
		t.Error("an unencodable value must be an error")
	}
}

type fakeCleaner struct{ err error }

func (f fakeCleaner) Cleanup() error { return f.err }

func TestRemoveTempReportsFailure(t *testing.T) {
	var stderr bytes.Buffer
	removeTemp(&stderr, fakeCleaner{})
	if stderr.Len() != 0 {
		t.Fatalf("a clean removal prints nothing, got %q", stderr.String())
	}
	removeTemp(&stderr, fakeCleaner{err: errors.New("permission denied")})
	if got := stderr.String(); got != "cadenza: could not remove temporary files: permission denied\n" {
		t.Fatalf("stderr = %q", got)
	}
}

func TestUpsertBlockCreatesPrivateFolders(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix permissions")
	}
	dir := filepath.Join(t.TempDir(), ".claude")
	if err := upsertBlock(filepath.Join(dir, "CLAUDE.md"), "guide"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o700 {
		t.Fatalf("new agent folder has mode %v; want 0700", st.Mode().Perm())
	}
}
