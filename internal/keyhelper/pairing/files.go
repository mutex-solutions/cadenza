package pairing

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	maxFile  = 4096   // bytes; none of the files comes near it
	unplaced = ".new" // ends the name of a file that is still being written
)

// read gives a file whole, if it is an ordinary file with no more rights than
// mode, in a folder nobody else may change.
func read(dir, name string, mode fs.FileMode) ([]byte, error) {
	folder, err := os.Stat(dir) //nolint:gosec // the helper's own folder
	if err != nil {
		return nil, err
	}
	if folder.Mode().Perm()&0o022 != 0 {
		return nil, fmt.Errorf("%s: other accounts may change this folder", dir)
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path) //nolint:gosec // one of three names in it
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&^mode != 0 {
		return nil, fmt.Errorf("%s: not an ordinary file with the rights %04o", path, mode)
	}
	f, err := os.Open(path) //nolint:gosec // as above
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxFile {
		return nil, damaged(path)
	}
	return b, nil
}

// damaged names the file and never says what is in it.
func damaged(path string) error {
	return fmt.Errorf("%s: damaged; cadenza-keyhelper reset starts anew", path)
}

// keep writes a file and has it on disk when it returns. place puts it under
// its name: os.Link only where there is none yet (fs.ErrExist), os.Rename
// also over an old one. A helper that is ended meanwhile leaves the file as it
// was or as it will be, and at most a rest that the next one sweeps away. Each
// write has a file of its own, so that none can place what another one wrote.
func keep(dir, name string, mode fs.FileMode, b []byte, place func(from, to string) error) error {
	if len(b) > maxFile {
		return fmt.Errorf("%s: %d bytes are too many", name, len(b))
	}
	f, err := os.CreateTemp(dir, name+".*"+unplaced) // for nobody else to read
	if err != nil {
		return err
	}
	from := f.Name()
	_, err = f.Write(b)
	// The rights are set by hand: the service's umask may take some away.
	if err = errors.Join(err, f.Chmod(mode), f.Sync(), f.Close()); err == nil {
		err = place(from, filepath.Join(dir, name))
	}
	if gone := os.Remove(from); !errors.Is(gone, fs.ErrNotExist) { //nolint:gosec // its own file; os.Rename took it
		err = errors.Join(err, gone)
	}
	if err != nil {
		return err
	}
	return syncFolder(dir)
}

// sweep removes what a helper that was ended while it wrote has left. Another
// one that writes at this moment can't place its file any more, and says so.
func sweep(dir string, names ...string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		ours := func(name string) bool { return strings.HasPrefix(e.Name(), name+".") }
		if !strings.HasSuffix(e.Name(), unplaced) || !slices.ContainsFunc(names, ours) {
			continue
		}
		err := os.Remove(filepath.Join(dir, e.Name())) //nolint:gosec // as in read
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// syncFolder makes a new name in the folder last through a power cut.
func syncFolder(dir string) error {
	d, err := os.Open(dir) //nolint:gosec // the helper's own folder
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
