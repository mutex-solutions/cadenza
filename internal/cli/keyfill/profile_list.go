//go:build linux || darwin

package keyfill

import (
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// maxHeld is how many files of a profile are held at the most. Of a fuller one
// nobody can say that it is gone.
const maxHeld = 1000

// list holds every file that is there before the filling. A browser puts new
// files in the place of old ones and removes others while it runs: a name says
// nothing then, but a file that is held says itself whether it still has one.
// One that goes while this looks had nothing of what is filled in.
func (p *Profile) list(folder *os.File, depth int) bool {
	if depth > maxDepth {
		return false
	}
	for {
		names, err := folder.Readdirnames(128)
		if len(names) == 0 {
			return err == io.EOF
		}
		if err != nil {
			return false
		}
		for _, name := range names {
			if err := p.listOne(folder, name, depth); err != nil && !errors.Is(err, unix.ENOENT) {
				return false
			}
		}
	}
}

var errUnclear = errors.New("not all of the profile can be held")

func (p *Profile) listOne(folder *os.File, name string, depth int) error {
	var st unix.Stat_t
	if err := unix.Fstatat(fd(folder), name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		p.listed++
		if p.listed > maxHeld {
			return errUnclear
		}
		return p.hold(folder, name, madeOf(&st))
	}
	child, is, err := openFolder(folder, name)
	if err != nil {
		return err
	}
	defer child.Close()
	if is != madeOf(&st) || is.dev != p.is.dev || !p.list(child, depth+1) {
		return errUnclear
	}
	return nil
}

// hold keeps a handle on a file, without reading it.
func (p *Profile) hold(folder *os.File, name string, id made) error {
	if _, ok := p.held[id]; ok {
		return nil
	}
	if len(p.held) >= maxHeld {
		return errUnclear
	}
	n, err := unix.Openat(fd(folder), name, holdFlags|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	var st unix.Stat_t
	if unix.Fstat(n, &st) != nil || madeOf(&st) != id {
		_ = unix.Close(n)
		return errUnclear
	}
	if p.held == nil {
		p.held = make(map[made]int)
	}
	p.held[id] = n
	return nil
}

// left reports whether a file that is held still has a name somewhere: it was
// moved away, or has another one outside.
func (p *Profile) left() bool {
	for _, n := range p.held {
		var st unix.Stat_t
		if unix.Fstat(n, &st) != nil || st.Nlink != 0 {
			return true
		}
	}
	return false
}

func (p *Profile) letGo() {
	for _, n := range p.held {
		_ = unix.Close(n)
	}
	p.held = nil
}
