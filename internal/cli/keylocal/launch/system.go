//go:build linux || darwin

package launch

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// maxLinks is how many links a path may lead through, as the system has it.
const maxLinks = 40

// OnlySystem reports whether only the system's owner can change what lies at
// path: the file, each folder above it, and each link on the way. Where this
// program is the system's owner itself, or sees made-up owners, it is false.
func OnlySystem(path string) bool {
	return os.Geteuid() != 0 && realOwners() && systemPath(path, systemEntry)
}

// systemPath walks from the root down, through links too, and asks entry about
// everything it passes.
func systemPath(path string, entry func(string) (link string, ok bool)) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	at, rest := "/", strings.Split(path, "/")
	if _, ok := entry(at); !ok {
		return false
	}
	for links := 0; len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "", ".":
			continue
		case "..": // at holds no link any more, so this is what the system does
			at = filepath.Dir(at)
			continue
		}
		link, ok := entry(filepath.Join(at, part))
		if !ok {
			return false
		}
		if link == "" {
			at = filepath.Join(at, part)
			continue
		}
		if links++; links > maxLinks {
			return false
		}
		if filepath.IsAbs(link) {
			at = "/"
		}
		rest = append(strings.Split(link, "/"), rest...)
	}
	return true
}

// systemEntry is where a link leads, "" for anything else. A folder others may
// write is refused with its sticky mark too: anyone can put a file there.
func systemEntry(path string) (link string, ok bool) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", false
	}
	if st, is := info.Sys().(*syscall.Stat_t); !is || st.Uid != 0 {
		return "", false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err = os.Readlink(path)
		return link, err == nil && link != ""
	}
	return "", info.Mode().Perm()&0o022 == 0
}
