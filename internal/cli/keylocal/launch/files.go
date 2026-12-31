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
	Unread  bool   `json:",omitempty"` // its contents aren't compared: there was no room for them
	Folder  bool   `json:",omitempty"` // the one that the command runs in: only which one it is counts
	Gone    bool   `json:",omitempty"` // there was no such file, and there must be none
	Started bool   `json:",omitempty"` // it is a program of the plan, not only given to one
	By      bool   `json:",omitempty"` // a first line led to it

	held *os.File // so that its number isn't given to another file meanwhile
}

// mostRead is the largest file whose contents are compared. Of a larger one its
// number, its size and its times count.
const mostRead = 256 << 20

// MostGiven is how much is read of all the files together that a command is
// given, with what runs them: about a second's work, and the same on every
// computer. The person waits for it before they are asked.
const MostGiven = 512 << 20

var errNoProgram = errors.New("no such program")

// ErrTooLarge is a command whose files are together more than MostGiven.
var ErrTooLarge = errors.New("too much to read")

// Look remembers the files of a plan. An UnclearError names a script of which
// it can't be told what would run it.
func Look(plan keywire.Request) (Files, error) {
	system, path := searchPaths(systemDirs(), plan.Program)
	l := looking{folder: plan.Folder, search: path}
	if own := folderOf(plan.Program); path != system {
		l.beside = own
	}
	err := l.all(plan, path)
	if l.tooLarge {
		err = ErrTooLarge
	}
	if err != nil {
		l.files.Close()
		return nil, err
	}
	return l.files, nil
}

type looking struct {
	folder, search string // search is the PATH that the command gets
	resolved       string // the folder as the system calls it, once that was asked for
	beside         string // the program's own folder, if it is searched too
	files          Files
	guessing       bool // what comes now is only found by its name
	always         bool // what comes now is read whatever room is left
	read           int64
	tooLarge       bool
}

func (l *looking) all(plan keywire.Request, pathEnv string) error {
	if !l.add(plan.Program, File{Search: pathEnv, Started: true}) {
		return errNoProgram
	}
	if !l.follow(plan.Program) {
		return &UnclearError{plan.Program}
	}
	l.inFolder()
	if err := l.started(plan); err != nil {
		return err
	}
	return l.arguments(given(plan))
}

// inFolder remembers which folder the command runs in: another one at its place
// has other files.
func (l *looking) inFolder() {
	held, err := hold(l.folder)
	if err != nil {
		return // it can't start there either
	}
	info, err := held.Stat()
	if err != nil || !info.IsDir() {
		_ = held.Close()
		return
	}
	f := stampOf(info)
	l.files = append(l.files, File{Path: l.folder, Folder: true, Dev: f.Dev, Ino: f.Ino, held: held})
}

func (l *looking) knows(path string) bool {
	return slices.ContainsFunc(l.files, func(f File) bool { return f.Path == path && f.Name == "" })
}

// add remembers the file at path, with what is known of how it was found.
func (l *looking) add(path string, as File) bool {
	if as.Name == "" {
		at := slices.IndexFunc(l.files, func(f File) bool { return f.Path == path && f.Name == "" && !f.Gone })
		if at >= 0 {
			l.files[at].Started = l.files[at].Started || as.Started
			l.files[at].By = l.files[at].By || as.By
			return true
		}
	}
	f, ok := lookAt(path, l.files, l.fits, l.guessing)
	if ok {
		f.Name, f.Search, f.Above, f.Started, f.By = as.Name, as.Search, as.Above, as.Started, as.By
		l.files = append(l.files, f)
	}
	return ok
}

// fits counts what sumOf will read of a file that isn't known yet.
func (l *looking) fits(info os.FileInfo) bool {
	if l.always || info.Size() > mostRead {
		return true
	}
	if l.read+info.Size() > MostGiven {
		l.tooLarge = !l.guessing
		return false
	}
	l.read += info.Size()
	return true
}

// follow remembers what a first line names, by the search that the command gets.
// It is false where that can't be told.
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

func (f File) sameFolder() bool {
	info, err := os.Stat(f.Path)
	if err != nil {
		return false
	}
	now := stampOf(info)
	return now.Dev == f.Dev && now.Ino == f.Ino
}

func (f File) same() bool {
	switch {
	case f.Folder:
		return f.sameFolder()
	case f.Name == gitHooks:
		return sumOfHooks(f.Above) == f.Sum
	case f.Above != "":
		if settingsAt(f.Name, f.Above) != f.Path {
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
	return f.sameContents()
}

func (f File) sameContents() bool {
	info, err := os.Stat(f.Path)
	if err != nil {
		return false
	}
	if f.Unread {
		return f.is(info)
	}
	sum := sumOf(f.Path, info)
	if f.Above != "" && sum != "" {
		return f.Sum == sum // settings that a tool wrote again, word for word
	}
	return f.is(info) && f.Sum == sum
}

// sumOf is the sum of what is in the file that info is about, "" where that
// isn't read, or where another one lies there by now. Of one that grows no more
// is read than info says: it isn't the same any more, whatever comes after that.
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
	if _, err := io.Copy(h, io.LimitReader(f, info.Size())); err != nil {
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

// lookAt remembers the file at path. One of known that is this very file may
// have been read already, by whatever path. Any other is read if it fits. If it doesn't, a
// guess is remembered without that.
func lookAt(path string, known Files, fits func(os.FileInfo) bool, guess bool) (File, bool) {
	held, err := hold(path)
	if errors.Is(err, os.ErrPermission) {
		held, err = nil, nil // a Mac holds only what can be read; its times still count
	}
	if err != nil {
		return File{}, false
	}
	stat := func() (os.FileInfo, error) { return os.Stat(path) }
	if held != nil {
		stat = held.Stat
	}
	info, err := stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = held.Close()
		return File{}, false
	}
	f := stampOf(info)
	f.Path, f.held = path, held
	if twin := known.twin(info); twin != nil {
		f.Sum = twin.Sum
	} else if fits(info) {
		f.Sum = sumOf(path, info)
	} else if f.Unread = guess; !guess {
		_ = held.Close()
		return File{}, false
	}
	return f, true
}

// twin is the one of them that is the file info is about, unchanged. One that
// wasn't read for want of room is none.
func (all Files) twin(info os.FileInfo) *File {
	for i := range all {
		if !all[i].Gone && !all[i].Unread && all[i].is(info) {
			return &all[i]
		}
	}
	return nil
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
