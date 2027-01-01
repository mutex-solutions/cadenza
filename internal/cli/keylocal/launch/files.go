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

// File is one of them. It stays the same while its contents do. Where those
// weren't read, its number, its size and its times count.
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
	Nothing bool   `json:",omitempty"` // of one that is Gone: nothing else was there either, no folder and no link
	Kind    uint32 `json:",omitempty"` // and what it was instead: a folder, a device
	System  string `json:",omitempty"` // it leads to this text, which only the system writes, and has to go on doing that
	Whole   string `json:",omitempty"` // of a script for node: its path without links, which has to stay that
	Tidied  bool   `json:",omitempty"` // node reads Path as it stands, so it has to lead there for node too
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

// MostSettings is how much is read of the settings and git's hooks together.
const MostSettings = 64 << 20

var errNoProgram = errors.New("no such program")

// ErrTooLarge is a command whose files are together more than MostGiven,
// or its settings more than MostSettings.
var ErrTooLarge = errors.New("too much to read")

// NoFolderError is a folder to run in that isn't there, or can't be opened.
type NoFolderError struct{ Folder string }

func (e *NoFolderError) Error() string { return "no folder " + e.Folder }

// Look remembers the files of a plan. An UnclearError names a script of which
// it can't be told what would run it.
func Look(plan keywire.Request) (Files, error) {
	system, path := searchPaths(systemDirs(), plan.Program)
	l := looking{folder: plan.Folder, search: path}
	if own := folderOf(plan.Program); path != system {
		l.beside = own
	}
	err := l.all(plan, path)
	if err == nil && l.hidden != "" {
		err = &UnsureStartError{Word: l.hidden, Why: BySystem}
	}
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
	read           int64
	settling       bool // what comes now is a setting
	settled        room
	tooLarge       bool
	interprets     bool   // an interpreter gets the words
	hidden         string // a path that leads to a file of the system's and doesn't say so
}

func (l *looking) all(plan keywire.Request, pathEnv string) error {
	if !l.add(plan.Program, File{Search: pathEnv, Started: true}) {
		return errNoProgram
	}
	if err := notGiven(plan.Program, slices.Concat(plan.Argv, []string{plan.Program})[0]); err != nil {
		return err
	}
	if err := l.runner(plan.Program, plan.Program); err != nil {
		return err
	}
	if err := l.inFolder(); err != nil {
		return err
	}
	if err := l.started(plan); err != nil {
		return err
	}
	return l.arguments(given(plan))
}

// inFolder remembers which folder the command runs in, and keeps it open: the
// command starts in this very one. Another one at its place has other files.
func (l *looking) inFolder() error {
	held, err := hold(l.folder)
	if err != nil {
		return &NoFolderError{l.folder}
	}
	info, err := held.Stat()
	if err != nil || !info.IsDir() {
		_ = held.Close()
		return &NoFolderError{l.folder}
	}
	f := stampOf(info)
	l.files = append(l.files, File{Path: l.folder, Folder: true, Dev: f.Dev, Ino: f.Ino, held: held})
	return nil
}

func (l *looking) knows(path string) bool {
	return slices.ContainsFunc(l.files, func(f File) bool { return f.Path == path && f.Name == "" })
}

// add remembers the file at path, with what is known of how it was found.
func (l *looking) add(path string, as File) bool {
	if as.Name == "" {
		at := slices.IndexFunc(l.files, func(f File) bool { return f.Path == path && f.Name == "" && !f.Gone && f.System == "" })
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
	if l.settling {
		fits := l.settled.fits(info)
		l.tooLarge = l.tooLarge || !fits
		return fits
	}
	if info.Size() > mostRead {
		return true
	}
	if l.read+info.Size() > MostGiven {
		l.tooLarge = !l.guessing
		return false
	}
	l.read += info.Size()
	return true
}

// room counts what is read of the settings.
type room int64

func (r *room) fits(info os.FileInfo) bool {
	*r += room(info.Size())
	return *r <= MostSettings
}

// runner remembers what runs a program, where that is a script. word is what it is
// started by.
func (l *looking) runner(path, word string) error {
	if !l.follow(path) {
		return unclear(path)
	}
	line, is, _ := firstLine(path)
	if is && !l.readWhole(path) {
		return unclear(path)
	}
	if is && l.namesNode(line) && !l.oneFile(path, word) {
		return &UnsureStartError{Word: path, Why: OddPath}
	}
	return nil
}

// readWhole reports whether the contents of a script were read. Those of a larger one may
// change while its times stay.
func (l *looking) readWhole(path string) bool {
	return slices.ContainsFunc(l.files, func(f File) bool { return f.Path == path && f.Sum != "" })
}

// follow remembers what a first line names, by the search that the command gets.
// It is false where that can't be told.
func (l *looking) follow(path string) bool {
	line, is, ok := firstLine(path)
	if !ok || !is {
		return ok
	}
	return l.followLine(line)
}

func (l *looking) followLine(line string) bool {
	by, name, ok := parseLine(line)
	if !ok || !l.interpreter(by, "") {
		return false
	}
	return name == "" || l.interpreter(lookup(name, l.search, runs), name)
}

// namesNode reports whether a first line that is clear names node.
func (l *looking) namesNode(line string) bool {
	by, name, _ := parseLine(line)
	if name != "" {
		by = lookup(name, l.search, runs)
	}
	return isNode(kind(by))
}

func (l *looking) interpreter(path, name string) bool {
	if path == "" || !l.add(path, File{Started: true, By: true, Name: name, Search: l.search}) {
		return false
	}
	if notGiven(path, name) != nil || path != "/usr/bin/env" && !isInterpreter(path) { // of that one parseLine knows the form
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
	case f.System != "":
		return onlySays(f.Path) == f.System
	case f.Name == gitHooks:
		return sumOfHooks(f.Above, new(room).fits) == f.Sum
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
		return f.staysGone()
	}
	return f.sameContents()
}

// staysGone: a program may open a folder or a pipe, too, where it was given the
// name of a file. Only what was there already may be there.
func (f File) staysGone() bool {
	if f.Nothing {
		return nothingAt(f.Path)
	}
	info, err := os.Stat(f.Path)
	return f.Path == "" || err != nil || !info.Mode().IsRegular() && kindOf(info) == f.Kind && !bySystem(f.Path)
}

// kindAt is what lies at a path where that is no file, 0 if nothing can be opened there.
func kindAt(path string) uint32 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return kindOf(info)
}

func kindOf(info os.FileInfo) uint32 { return uint32(info.Mode().Type()) }

func nothingAt(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func (f File) sameContents() bool {
	if whole, err := filepath.EvalSymlinks(f.Path); f.Whole != "" && (err != nil || whole != f.Whole) {
		return false
	}
	if f.Tidied && asNode(f.Path) != f.Whole || bySystem(f.Path) {
		return false
	}
	info, err := os.Stat(f.Path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return f.stays(info)
}

// stays reports whether the file at the path of f, which info is about, is still
// the same: by what is in it where that was read, for a tool may write it again
// word for word.
func (f File) stays(info os.FileInfo) bool {
	if f.Unread || f.Sum == "" {
		return f.is(info)
	}
	sum, ok := sumOf(f.Path, info)
	return ok && info.Size() == f.Size && sum == f.Sum
}

// folder is the open folder that the command runs in, nil if it isn't held.
func (all Files) folder() *os.File {
	for _, f := range all {
		if f.Folder {
			return f.held
		}
	}
	return nil
}

// sumOf is the sum of what is in the file that info is about, "" where that
// isn't read, or where another one lies there by now. ok is false where it is longer or
// shorter than info says, for it grows or is none of a disk: a byte more is read than
// that, and never more.
func sumOf(path string, info os.FileInfo) (sum string, ok bool) {
	if info.Size() > mostRead {
		return "", true
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", true
	}
	defer f.Close()
	if now, err := f.Stat(); err != nil || !os.SameFile(now, info) {
		return "", true
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, info.Size()+1))
	if err != nil {
		return "", true
	}
	return hex.EncodeToString(h.Sum(nil)), n == info.Size()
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
		sum, ok := sumOf(path, info)
		if !ok {
			_ = held.Close()
			return File{}, false
		}
		f.Sum = sum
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
