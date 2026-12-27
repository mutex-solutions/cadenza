package adminfacts

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const maxLinks = 40

// walk visits the folders of an absolute path from the top and then the file,
// through every symbolic link. inside says that the next part of the path is
// there. The part that is missing ends the walk.
func walk(file string, visit func(at string, about fs.FileInfo, inside bool)) error {
	at, todo, links := "/", strings.Split(file, "/"), 0
	about, err := os.Lstat(at)
	if err != nil {
		return err
	}
	for ; len(todo) > 0; todo = todo[1:] {
		switch todo[0] {
		case "", ".":
			continue
		case "..":
			at = path.Dir(at)
			if about, err = os.Lstat(at); err != nil {
				return err
			}
			continue
		}
		next := path.Join(at, todo[0])
		found, err := os.Lstat(next)
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return err
		}
		visit(at, about, true)
		if found.Mode()&fs.ModeSymlink == 0 {
			at, about = next, found
			continue
		}
		target, err := os.Readlink(next)
		if links++; err != nil || links > maxLinks {
			return errors.Join(err, errors.New("too many links"))
		}
		if path.IsAbs(target) {
			at = "/"
			if about, err = os.Lstat(at); err != nil {
				return err
			}
		}
		todo = append(append([]string{""}, strings.Split(target, "/")...), todo[1:]...)
	}
	visit(at, about, false)
	return nil
}

// canWrite is whether the person can change a file, or put another in its
// place: yes when they can write it or a folder above it.
func (j job) canWrite(ctx context.Context, who person, file string) keywire.Admin {
	answer := keywire.AdminNo
	err := walk(file, func(at string, about fs.FileInfo, inside bool) {
		answer = keywire.Strongest(answer, j.mayWrite(ctx, who, at, about, inside))
	})
	if err != nil {
		return keywire.Strongest(answer, keywire.AdminUnknown)
	}
	return answer
}

func (j job) mayWrite(ctx context.Context, who person, at string, about fs.FileInfo, inside bool) keywire.Admin {
	uid, gid, known := owner(about)
	mode := about.Mode()
	if inside && mode&fs.ModeSticky != 0 {
		mode &^= 0o022 // only the owner of what is inside can replace it
	}
	switch {
	case !known:
		return keywire.AdminUnknown
	case uid == who.uid, mode&0o002 != 0, mode&0o020 != 0 && slices.Contains(who.gids, gid):
		return keywire.AdminYes
	case j.moreRights(ctx, at):
		return keywire.AdminUnknown
	}
	return keywire.AdminNo
}

// moreRights is whether a file has an access list, which its mode doesn't show.
func (j job) moreRights(ctx context.Context, file string) bool {
	if j.system != "darwin" {
		return hasACL(file)
	}
	// One line for the file, and one for each right in its list.
	s, err := j.run(ctx, "/bin/ls", "-lde", file)
	return err != nil || s.exit != 0 || s.errs != "" || strings.Count(s.out, "\n") != 1
}

// onlyRoots is whether nobody but root can have written a program or put it
// where it is. The job runs no other.
func (j job) onlyRoots(file string) bool {
	fine := true
	err := walk(file, func(_ string, about fs.FileInfo, inside bool) {
		uid, _, known := owner(about)
		sticky := inside && about.Mode()&fs.ModeSticky != 0
		fine = fine && known && (uid == 0 || uid == j.root) && (sticky || about.Mode()&0o022 == 0)
	})
	return fine && err == nil
}
