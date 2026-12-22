package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// replaceFile writes path with write, beside it first: whatever was at path
// stays until the new content is complete, and stays when write fails. A new
// file gets the usual mode, an existing one keeps its own, and a link still
// points at the file it named. Something that is not a file (a pipe,
// /dev/stdout) can't be replaced and is written as it is.
func replaceFile(path string, write func(io.Writer) error) error {
	mode := os.FileMode(0o666) // less the umask, as os.Create makes it
	old, err := os.Stat(path)  //nolint:gosec // the operator names the file to write on their own server
	switch {
	case err == nil && old.IsDir():
		return kernel.Invalid("%s is a folder", path).WithFix("name the file to write")
	case err == nil && !old.Mode().IsRegular():
		return writeTo(path, os.O_WRONLY, mode, write)
	case err == nil:
		mode = old.Mode().Perm()
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	if path, err = linkTarget(path); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(path), "."+kernel.NewID("tmp"))
	err = writeTo(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode, write)
	if err == nil && old != nil {
		err = os.Chmod(tmp, mode) //nolint:gosec // this command's own file; the umask may have taken some of its mode
	}
	if err == nil {
		err = os.Rename(tmp, path) //nolint:gosec // to where the operator asked
	}
	if err != nil {
		_ = os.Remove(tmp) //nolint:gosec // the file this command just made
	}
	return err
}

// writeTo opens path, runs write on it and closes it.
func writeTo(path string, flag int, mode os.FileMode, write func(io.Writer) error) error {
	f, err := os.OpenFile(path, flag, mode) //nolint:gosec // the operator names the file to write on their own server
	if err != nil {
		return err
	}
	return errors.Join(write(f), f.Close())
}

// linkTarget is the file path names through symbolic links, which may not
// exist yet; a path that is no link is itself.
func linkTarget(path string) (string, error) {
	for range 40 { // as many links as Linux follows
		to, err := os.Readlink(path)
		if err != nil {
			return path, nil //nolint:nilerr // not a link, or nothing there yet
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(path), to)
		}
		path = to
	}
	return "", kernel.Invalid("%s is a loop of links", path)
}
