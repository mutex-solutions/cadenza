package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

func writeText(text string) func(io.Writer) error {
	return func(w io.Writer) error { _, err := io.WriteString(w, text); return err }
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	if b, err := os.ReadFile(path); err != nil || string(b) != want {
		t.Fatalf("%s: %q %v, want %q", filepath.Base(path), b, err, want)
	}
}

// A failed write leaves what was there and nothing beside it; a good one
// replaces it and keeps its mode.
func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.cadenza")
	if err := os.WriteFile(path, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := errors.New("broken")
	err := replaceFile(path, func(w io.Writer) error { _, _ = io.WriteString(w, "half"); return broken })
	if !errors.Is(err, broken) {
		t.Fatalf("failed write: %v", err)
	}
	wantFile(t, path, "precious")
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Fatalf("left behind: %v", left)
	}
	if err := replaceFile(path, writeText("new")); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, "new")
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	if err := replaceFile(dir, writeText("x")); err == nil {
		t.Fatal("replaced a folder")
	}
}

// A new file gets the mode os.Create gives one.
func TestReplaceFileMakesAUsualFile(t *testing.T) {
	dir := t.TempDir()
	usual, err := os.Create(filepath.Join(dir, "usual"))
	if err != nil {
		t.Fatal(err)
	}
	usual.Close()
	if err := replaceFile(filepath.Join(dir, "new"), writeText("new")); err != nil {
		t.Fatal(err)
	}
	want, _ := os.Stat(filepath.Join(dir, "usual"))
	got, err := os.Stat(filepath.Join(dir, "new"))
	if err != nil || got.Mode() != want.Mode() {
		t.Fatalf("mode %v %v, want %v", got.Mode(), err, want.Mode())
	}
}

// Through a link the file it names is replaced and the link stays, also when
// that file does not exist yet.
func TestReplaceFileThroughALink(t *testing.T) {
	dir := t.TempDir()
	link, target := filepath.Join(dir, "link"), filepath.Join(dir, "target")
	if err := os.Symlink("target", link); err != nil {
		t.Skip("no symbolic links here")
	}
	for _, text := range []string{"first", "second"} {
		if err := replaceFile(link, writeText(text)); err != nil {
			t.Fatal(err)
		}
		wantFile(t, target, text)
	}
	if err := replaceFile(link, func(io.Writer) error { return os.ErrInvalid }); err == nil {
		t.Fatal("a failed write succeeded")
	}
	wantFile(t, link, "second")
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link is gone: %v %v", st, err)
	}
}

// A pipe is written as it is: renaming a file over /dev/stdout would replace
// the device.
func TestReplaceFileWritesToAPipe(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs /proc/self/fd")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	err = replaceFile(filepath.Join("/proc/self/fd", strconv.Itoa(int(w.Fd()))), writeText("piped"))
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(r); err != nil || string(b) != "piped" {
		t.Fatalf("%q %v", b, err)
	}
}
