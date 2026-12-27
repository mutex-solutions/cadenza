package lifecycle

import (
	"errors"
	"io/fs"
	"os"
	"path"
)

// folder makes a folder of root's that everybody can read, whatever root's
// umask is.
func folder(dir string) error {
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) { //nolint:gosec // no secret lies there, and the helper reads it
		return err
	}
	return os.Chmod(dir, 0o755) //nolint:gosec // the same
}

// put replaces a file in a folder only root can write: after a crash it is the
// old one or the new one.
func put(file, body string) error {
	draft := file + ".new"
	if err := os.RemoveAll(draft); err != nil { // left by a command that was killed
		return err
	}
	defer os.Remove(draft)
	f, err := os.OpenFile(draft, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, wrote := f.WriteString(body)
	if err := errors.Join(wrote, f.Chmod(0o644), f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(draft, file); err != nil {
		return err
	}
	return flush(path.Dir(file))
}

// drop deletes a file for good before the next step. A missing one is fine.
func drop(file string) error {
	if err := os.RemoveAll(file); err != nil {
		return err
	}
	return flush(path.Dir(file))
}

// flush brings a folder's changes to the disk.
func flush(dir string) error {
	f, err := os.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}
