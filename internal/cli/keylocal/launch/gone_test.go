//go:build linux || darwin

package launch

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Where a command is given a name and nothing is there, nothing may be there when
// it starts: python runs a folder, too, and reads a pipe or what a link leads to.
func TestWhereNothingWasNothingMayBe(t *testing.T) {
	for name, appear := range map[string]func(path, other string) error{
		"a file": func(path, _ string) error { return os.WriteFile(path, []byte("x"), 0o600) },
		"a folder": func(path, _ string) error {
			if err := os.Mkdir(path, 0o700); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(path, "__main__.py"), []byte("x"), 0o600)
		},
		"an empty folder":         func(path, _ string) error { return os.Mkdir(path, 0o700) },
		"a pipe":                  func(path, _ string) error { return syscall.Mkfifo(path, 0o600) },
		"a link to a folder":      func(path, other string) error { return os.Symlink(other, path) },
		"a link to nothing":       func(path, other string) error { return os.Symlink(other+"/none", path) },
		"a folder where a/b is":   func(path, _ string) error { return os.MkdirAll(path+"/b", 0o700) },
		"nothing, as it was then": nil,
	} {
		t.Run(name, func(t *testing.T) {
			dir := wholeDir(t)
			bin, other := folder(t, dir, "bin"), folder(t, dir, "other")
			file(t, bin, "tool", "#!/bin/sh\n")
			files, err := Look(keywire.Request{Program: filepath.Join(bin, "tool"), Argv: []string{"tool", "script"}, Folder: dir})
			if err != nil {
				t.Fatal(err)
			}
			defer files.Close()
			if !files.Same() {
				t.Fatal("changed before anything happened")
			}
			if appear == nil {
				return
			}
			if err := appear(filepath.Join(dir, "script"), other); err != nil {
				t.Fatal(err)
			}
			if files.Same() {
				t.Error("taken for unchanged")
			}
		})
	}
}

// A folder that a command is given was there, and may fill up meanwhile.
func TestAFolderThatIsGivenMayFillUp(t *testing.T) {
	dir := wholeDir(t)
	bin, given := folder(t, dir, "bin"), folder(t, dir, "given")
	file(t, bin, "tool", "#!/bin/sh\n")
	files, err := Look(keywire.Request{Program: filepath.Join(bin, "tool"), Argv: []string{"tool", "given"}, Folder: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	file(t, given, "new", "x")
	if !files.Same() {
		t.Error("a folder with one more file is taken for another")
	}
}
