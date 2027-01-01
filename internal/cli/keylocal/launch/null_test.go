//go:build linux || darwin

package launch

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// The file that is always empty is given to many commands, by its name or by a link.
func TestTheEmptyDeviceIsAFileLikeOthers(t *testing.T) {
	dir := wholeDir(t)
	if err := os.Symlink("/dev/null", filepath.Join(dir, "empty")); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{
		{"cat", "/dev/null"}, {"cat", "empty"}, {"cat", "--output=/dev/null"}, {"cat", "-o/dev/null"},
		{"sh", "-c", "true >/dev/null 2>/dev/null"}, {"sh", "-c", "cat ./empty"},
	} {
		if files := looked(t, keywire.Request{Program: "/bin/" + argv[0], Argv: argv, Folder: dir}); !files.Same() {
			t.Errorf("%q: not the same, and nothing has changed", argv)
		}
	}
}

// The contents of a script have to be compared, so it isn't larger than what is read.
func TestAScriptIsNotLargerThanWhatIsCompared(t *testing.T) {
	dir := wholeDir(t)
	path := file(t, dir, "own", "#!/bin/sh\n")
	for size, fits := range map[int64]bool{1 << 20: true, mostRead + 1: false} {
		if err := os.Truncate(path, size); err != nil { // takes no room on the disk
			t.Fatal(err)
		}
		for _, plan := range []keywire.Request{{Program: path, Argv: []string{path}, Folder: dir}, {Program: "/bin/sh", Argv: []string{"sh", "./own"}, Folder: dir}} {
			files, err := Look(plan)
			files.Close()
			if unclear := new(UnclearError); fits != (err == nil) || !fits && !errors.As(err, &unclear) {
				t.Errorf("%q, %d bytes: %v", plan.Argv, size, err)
			}
		}
	}
}

// What was no file stays what it was: a folder or the empty device doesn't become a pipe.
func TestWhatIsNoFileStaysWhatItIs(t *testing.T) {
	dir := wholeDir(t)
	path := filepath.Join(dir, "l")
	for name, lay := range map[string]func() error{
		"the empty device": func() error { return os.Symlink(os.DevNull, path) },
		"a folder":         func() error { return os.Mkdir(path, 0o700) },
	} {
		if err := lay(); err != nil {
			t.Fatal(err)
		}
		files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", "l"}, Folder: dir})
		if !files.Same() {
			t.Errorf("%s: not the same, and nothing has changed", name)
		}
		if err := errors.Join(os.Remove(path), syscall.Mkfifo(path, 0o600)); err != nil {
			t.Fatal(err)
		}
		if files.Same() {
			t.Errorf("%s: a pipe in its place passes as the same", name)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}
