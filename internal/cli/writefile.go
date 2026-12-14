package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// newFileMode is the mode of an instruction file or skill setup creates.
// An existing file keeps its own mode.
const newFileMode = 0o644

// readIfExists reads path, following symlinks; a missing file reads as empty.
func readIfExists(path string) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// exists reports whether path, or the file a symlink at path points to,
// exists.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// writeIfChanged writes body to path unless it already holds exactly that,
// and reports whether it wrote.
func writeIfChanged(path, body string) (bool, error) {
	old, err := readIfExists(path)
	if err != nil || old == body {
		return false, err
	}
	return true, writeThrough(path, body)
}

// writeThrough replaces the content of path the way an editor does: a
// symlink (an instruction file kept in a dotfiles repository) stays a
// symlink and the file it points to is updated; an existing file keeps its
// mode. The new content is written next to the target and renamed over it,
// so a crash never leaves half a file.
func writeThrough(path, body string) error {
	target, err := resolveTarget(path)
	if err != nil {
		return err
	}
	mode := fs.FileMode(newFileMode)
	if st, err := os.Stat(target); err == nil {
		mode = st.Mode().Perm()
	}
	// Agent folders such as ~/.claude also hold the agent's credentials: a
	// folder we create is private. One that exists keeps its permissions.
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(target, []byte(body), mode)
}

// resolveTarget is the file path stands for: itself, or where its symlinks
// lead, also when the last link points to a file that does not exist yet.
func resolveTarget(path string) (string, error) {
	target, err := filepath.EvalSymlinks(path)
	if err == nil {
		return target, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	st, lerr := os.Lstat(path)
	if lerr != nil || st.Mode()&fs.ModeSymlink == 0 {
		// Not a symlink: a new file.
		return path, nil //nolint:nilerr // a path that does not exist yet is the file to create
	}
	link, err := os.Readlink(path)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(link) {
		link = filepath.Join(filepath.Dir(path), link)
	}
	return link, nil
}

// emptyOut removes a file Cadenza filled alone. Through a symlink it only
// empties the target, so the link and the user's dotfiles stay in place.
func emptyOut(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if st.Mode()&fs.ModeSymlink != 0 {
		return writeThrough(path, "")
	}
	return os.Remove(path)
}
