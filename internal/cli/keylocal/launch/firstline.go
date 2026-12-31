//go:build linux || darwin

package launch

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	Shut   bool   // it can't be read
	By     string // how the interpreter that its first line means is named before it, "" if that isn't known
}

func (e *UnclearError) Error() string { return "unclear what runs " + e.Script }

func unclear(script string) error {
	f, err := os.OpenFile(script, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err == nil {
		_ = f.Close()
	}
	e := &UnclearError{Script: script, Shut: errors.Is(err, os.ErrPermission)}
	if line, is, ok := firstLine(script); ok && is {
		e.By = meant(line)
	}
	return e
}

var named = regexp.MustCompile(`^\s*(?:/usr/bin/env\s+(?:-S\s*)?)?(\S+)`)

// takesAFile are programs that run a script too, but only one that stands behind -f.
var takesAFile = regexp.MustCompile(`^(?:[gmn]?awk|g?sed|g?make)[-0-9.]*$`)

// withFile are options that end with the f before that file.
var withFile = regexp.MustCompile(`^(?:-[A-Za-z]+ )*-[A-Za-z]*f$`)

// meant is the interpreter of a line that is refused, as a person can name it
// before the script instead, "" if it isn't known how. sed -nf prints less than sed
// -f, so the options of such a line stay, or none is named.
func meant(line string) string {
	m := named.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	name, options := filepath.Base(m[1]), strings.Join(strings.Fields(line[len(m[0]):]), " ")
	switch {
	case interpreters.MatchString(name), name == "expect":
		return name
	case !takesAFile.MatchString(name):
	case options == "":
		return name + " -f"
	case withFile.MatchString(options):
		return name + " " + options
	}
	return ""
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

// One interpreter by its whole path, with at most one option, or one name. Every
// system reads these alike.
var interpreter = regexp.MustCompile(`^(/[A-Za-z0-9_+@./-]+)(?:[ \t]+(-[A-Za-z]+))?$`)

// harmless are the options that a first line may carry, by the interpreter's
// name: with each of them it runs the script itself. With another one it might not.
var harmless = regexp.MustCompile(`^(?:(?:sh|dash|ash|ksh|zsh) -[eux]+|bash -[Eeuxp]+|pythonw?(?:\d+(?:\.\d+)*)? -[uEIBOsP]+|perl(?:\d+(?:\.\d+)*)? -[wT]+)$`)

// takes reports whether the interpreter may have this option, by its own name
// and by that of the file a link leads to.
func takes(by, option string) bool {
	return option == "" || !slices.ContainsFunc(namesOf(by), func(name string) bool { return !harmless.MatchString(name + " " + option) })
}

// isInterpreter reports whether a program runs the file that it is given, by its
// own name and by that of the file a link leads to. Any other might take the path
// of the script for something else: awk and sed for their program, make for what
// it is to make.
func isInterpreter(program string) bool {
	return !slices.ContainsFunc(namesOf(program), func(name string) bool { return !interpreters.MatchString(name) })
}

// perlsLine is the first line of a script as perl reads it when it is given
// one: a mark of UTF-8, blanks and a colon may stand before it. If "perl" isn't
// in it, perl starts what it names instead. another says that it does, ok that
// this can be told.
func perlsLine(path string) (line string, another, ok bool) {
	line, script, ok := firstLine(path)
	if !ok || script && strings.ContainsRune(line, 0) || wide(line) {
		return "", false, false
	}
	if !script {
		line = strings.TrimLeft(strings.TrimPrefix(line, "\xef\xbb\xbf"), " \t\n\v\f\r")
		line, script = strings.CutPrefix(strings.TrimPrefix(line, ":"), "#!")
	}
	return line, script && !strings.Contains(line, "perl"), !script || !strings.ContainsRune(line, 0)
}

// wide is a line that may be UTF-16 or UTF-32, which perl reads too: it has a mark
// of that, or a NUL as one of its first two bytes.
func wide(line string) bool {
	return strings.HasPrefix(line, "\xff\xfe") || strings.HasPrefix(line, "\xfe\xff") || strings.ContainsRune(line[:min(len(line), 2)], 0)
}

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
	if m == nil || filepath.Clean(m[1]) != m[1] || filepath.Base(m[1]) == "env" || !takes(m[1], m[2]) {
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
