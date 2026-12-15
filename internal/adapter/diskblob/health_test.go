package diskblob

import (
	"context"
	"os"
	"path/filepath"
	"testing"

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
