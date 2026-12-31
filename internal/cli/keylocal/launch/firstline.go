//go:build linux || darwin

package launch

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// maxLine is as much of a first line as is read. The system may cut it even
// shorter, so a program that is named close to that end is not taken for known.
const maxLine, maxNamed = 512, 250

// UnclearError is a script of which nobody can say what would run it: a first
// line that names nothing, something that isn't there, or a search of its own.
type UnclearError struct {
	Script string
	Shut   bool // it can't be read
}

func (e *UnclearError) Error() string { return "unclear what runs " + e.Script }

func unclear(script string) error {
	f, err := os.OpenFile(script, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err == nil {
		_ = f.Close()
	}
	return &UnclearError{Script: script, Shut: errors.Is(err, os.ErrPermission)}
}

// firstLine reads the interpreter of a script. Only the system may supply
// a program whose first line cannot be read.
func firstLine(path string) (line string, script, ok bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false, false
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", false, OnlySystem(path)
	}
	defer f.Close()
	line, err = bufio.NewReader(io.LimitReader(f, maxLine)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", false, OnlySystem(path)
	}
	line, script = strings.CutPrefix(line, "#!")
	return line, script, true
}

// One interpreter by its whole path, with at most one option that holds no path,
// or one name. Every system reads these alike.
var interpreter = regexp.MustCompile(`^(/[A-Za-z0-9_+@./-]+)(?:[ \t]+--?[A-Za-z][A-Za-z0-9-]*)?$`)
var viaEnv = regexp.MustCompile(`^/usr/bin/env[ \t]+([A-Za-z0-9_][A-Za-z0-9_+@.-]*)$`)

func parseLine(line string) (by, name string, ok bool) {
	line = strings.Trim(strings.TrimSuffix(line, "\n"), " \t")
	if len(line) > maxNamed {
		return "", "", false
	}
	if m := viaEnv.FindStringSubmatch(line); m != nil {
		return "/usr/bin/env", m[1], m[1] != "env"
	}
	m := interpreter.FindStringSubmatch(line)
	if m == nil || filepath.Clean(m[1]) != m[1] || filepath.Base(m[1]) == "env" {
		return "", "", false
	}
	return m[1], "", true
}

func lookup(name, search string, runs func(string) bool) string {
	for _, dir := range filepath.SplitList(search) {
		if path := strings.TrimSuffix(dir, "/") + "/" + name; runs(path) {
			return path
		}
	}
	return ""
}

func runs(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && unix.Access(path, unix.X_OK) == nil
}
