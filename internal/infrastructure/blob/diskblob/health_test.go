package diskblob

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	s, err := New(Config{Dir: dir, BaseURL: "http://x", Secret: testSecret})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(filepath.Join(dir, "tmp")); len(left) != 0 {
		t.Fatalf("the probe must not be left behind: %v", left)
	}
	if err := os.RemoveAll(filepath.Join(dir, "tmp")); err != nil {
		t.Fatal(err)
	}
	if err := s.Check(context.Background()); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("a folder that cannot take a file must fail: %v", err)
	}
}

// Start-up removes the temp files a crash left behind, but not ones young
// enough to belong to an upload still running, nor anything else.
func TestStartupDropsStaleTempFiles(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	if err := os.MkdirAll(tmp, 0o750); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	for _, name := range []string{"put-old", "health-old", "put-new", "keep-me"} {
		p := filepath.Join(tmp, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if name != "put-new" {
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := New(Config{Dir: dir, BaseURL: "http://x", Secret: testSecret}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"put-old": false, "health-old": false, "put-new": true, "keep-me": true} {
		if _, err := os.Stat(filepath.Join(tmp, name)); (err == nil) != want {
			t.Errorf("%s: present = %v, want %v", name, err == nil, want)
		}
	}
}
