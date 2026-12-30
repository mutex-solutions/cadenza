//go:build linux || darwin

package launch

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Files are what a request starts, as it was when the person was asked: the
// program first, its interpreters, each file argument and the settings of the
// folder that its programs read.
type Files []File

// File is one of them. It is another one as soon as anything here differs.
type File struct {
	Path           string
	Dev, Ino       uint64
	Size           int64
	Changed, Wrote [2]int64
	Sum            string `json:",omitempty"` // of what is in it, "" if it can't be read or is larger than mostRead

	Name    string `json:",omitempty"` // what led to it by a search, which has to come to it again
	Search  string `json:",omitempty"` // the folders of that search. Of the program: the ones of its PATH
	Above   string `json:",omitempty"` // the folder in which, and above which, Name was looked for instead
	Gone    bool   `json:",omitempty"` // there was no such file, and there must be none
	Started bool   `json:",omitempty"` // it is a program of the plan, not only given to one
	By      bool   `json:",omitempty"` // a first line led to it

	held *os.File // so that its number isn't given to another file meanwhile
}

// mostRead is the largest file whose contents are compared. Of a larger one its
// number, its size and its times count.
const mostRead = 256 << 20

var errNoProgram = errors.New("no such program")

// Look remembers the files of a plan. An UnclearError names a script of which
// it can't be told what would run it.
func Look(plan keywire.Request) (Files, error) {
	system, path := searchPaths(systemDirs(), plan.Program)
	l := looking{folder: plan.Folder, search: system}
	err := l.all(plan, path)
	if err != nil {
		l.files.Close()
		return nil, err
	}
	return l.files, nil
}

type looking struct {
	folder, search string
	files          Files
}

func (l *looking) all(plan keywire.Request, pathEnv string) error {
	if !l.add(plan.Program, File{Search: pathEnv, Started: true}) {
		return errNoProgram
	}
	if !l.follow(plan.Program) {
		return &UnclearError{plan.Program}
	}
	return l.arguments(plan.Argv)
}

func (l *looking) arguments(argv []string) error {
	for i, arg := range argv {
		if i == 0 || arg == "" {
			continue
		}
		path := l.whole(arg)
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			if !l.knows(path) {
				l.files = append(l.files, File{Path: path, Gone: true})
			}
			continue
		}
		runnable := runs(path)
		if !l.add(path, File{Started: runnable}) || runnable && !l.follow(path) {
			return &UnclearError{path}
		}
	}
	if !l.files.Settings() {
		return nil
	}
	for _, name := range settingsNames {
		path := nearest(name, l.folder)
		if path == "" {
			l.files = append(l.files, File{Name: name, Above: l.folder, Gone: true})
		} else if !l.add(path, File{Name: name, Above: l.folder}) {
			return &UnclearError{path}
		}
	}
	return nil
}

func (l *looking) whole(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(l.folder, path)
}

func (l *looking) knows(path string) bool {
	return slices.ContainsFunc(l.files, func(f File) bool { return f.Path == path && f.Name == "" })
}

// add remembers the file at path, with what is known of how it was found.
func (l *looking) add(path string, as File) bool {
	if as.Name == "" && !as.Started && l.knows(path) {
		return true
	}
	f, ok := lookAt(path)
	if ok {
		f.Name, f.Search, f.Above, f.Started, f.By = as.Name, as.Search, as.Above, as.Started, as.By
		l.files = append(l.files, f)
	}
	return ok
}

// A program and each runnable argument can name an interpreter.
func (l *looking) follow(path string) bool {
	line, is, ok := firstLine(path)
	if !ok {
		return false
	}
	if !is {
		return true
	}
	by, name, ok := parseLine(line)
	if !ok || !l.interpreter(by, "") {
		return false
	}
	return name == "" || l.interpreter(lookup(name, l.search, runs), name)
}

func (l *looking) interpreter(path, name string) bool {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || filepath.Base(resolved) == "env" && path != "/usr/bin/env" {
		return false
	}
	if path == "" || !l.add(path, File{Started: true, By: true, Name: name, Search: l.search}) {
		return false
	}
	_, script, ok := firstLine(path)
	return ok && !script
}

// Same reports whether all of them are still what they were.
func (all Files) Same() bool {
	return !slices.ContainsFunc(all, func(f File) bool { return !f.same() })
}

func (f File) same() bool {
	switch {
	case f.Above != "":
		if nearest(f.Name, f.Above) != f.Path {
			return false
		}
	case f.Name != "":
		if lookup(f.Name, f.Search, runs) != f.Path {
			return false
		}
	}
	if f.Gone {
		info, err := os.Stat(f.Path)
		return f.Path == "" || err != nil || !info.Mode().IsRegular()
	}
	info, err := os.Stat(f.Path)
	if err != nil {
		return false
	}
	sum := sumOf(f.Path, info)
	if f.Above != "" && sum != "" {
		return f.Sum == sum // settings that a tool wrote again, word for word
	}
	return f.is(info) && f.Sum == sum
}

// sumOf is the sum of what is in the file that info is about, "" where that
// isn't read, or where another one lies there by now.
func sumOf(path string, info os.FileInfo) string {
	if info.Size() > mostRead {
		return ""
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	defer f.Close()
	if now, err := f.Stat(); err != nil || !os.SameFile(now, info) {
		return ""
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, mostRead)); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Close lets go of them.
func (all Files) Close() {
	for _, f := range all {
		if f.held != nil {
			_ = f.held.Close()
		}
	}
}

func lookAt(path string) (File, bool) {
	held, err := hold(path)
	if err != nil {
		return File{}, false
	}
	info, err := held.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = held.Close()
		return File{}, false
	}
	f := stampOf(info)
	f.Path, f.held, f.Sum = path, held, sumOf(path, info)
	return f, true
}

func (f File) is(info os.FileInfo) bool {
	now := stampOf(info)
	return now.Ino != 0 && now.Dev == f.Dev && now.Ino == f.Ino && now.Size == f.Size && now.Changed == f.Changed && now.Wrote == f.Wrote
}

func stampOf(info os.FileInfo) File {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return File{}
	}
	changed, wrote := times(st)
	return File{Dev: uint64(st.Dev), Ino: st.Ino, Size: st.Size, Changed: changed, Wrote: wrote} //nolint:gosec,unconvert,nolintlint // its type differs by system
}
