package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// movedAsideDir is the folder in the file storage that keeps the damaged
// files a forced restore took out. The server never looks there.
const movedAsideDir = "damaged-before-restore"

// fitsFiles checks that stored files can go into blobDir: it is empty unless
// force is given, and none of its folders is a link, which a restore would
// follow out of the file storage and a backup can't read.
func fitsFiles(blobDir string, force bool) error {
	store := filepath.Join(blobDir, "sha256")
	entries, err := os.ReadDir(store)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(entries) > 0 && !force {
		return kernel.Conflict("%s already holds files", blobDir).WithFix("restore into an empty data folder, or pass --force")
	}
	paths := []string{store, filepath.Join(blobDir, movedAsideDir)}
	for _, e := range entries {
		paths = append(paths, filepath.Join(store, e.Name()))
	}
	for _, p := range paths {
		if fi, err := os.Lstat(p); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return kernel.Conflict("%s is a link, and a restore writes only inside the server's own file storage", p).
				WithFix("put a real folder with the same files in its place, then restore again")
		}
	}
	return nil
}

// restoreFiles puts the backup's files, unpacked in from, into blobDir. With
// force it then moves the damaged files that are left there aside and returns
// where they are now.
func restoreFiles(from, blobDir string, m Manifest, force bool, flush restoreSync) ([]string, error) {
	store := filepath.Join(blobDir, "sha256")
	placed := make(map[string]bool, m.Files)
	if m.Files > 0 {
		if err := placeFiles(from, store, placed); err != nil {
			return nil, err
		}
	}
	var moved []string
	var err error
	if force && blobDir != "" {
		moved, err = moveDamagedAside(store, filepath.Join(blobDir, movedAsideDir), placed)
	}
	if err == nil && (len(placed) > 0 || len(moved) > 0) {
		err = flush.syncPaths(from, blobDir, placed, moved)
	}
	return moved, err
}

// placeFiles moves the unpacked files into the server's file folder and notes
// each in placed. A file already there is kept only when its bytes still
// match its name: a damaged or unreadable one is replaced with the backup's,
// which was checked.
func placeFiles(from, to string, placed map[string]bool) error {
	return eachFile(from, func(p, rel string) error {
		placed[rel] = true
		dst := filepath.Join(to, rel)
		if holdsItsHash(dst, rel) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		return os.Rename(p, dst)
	})
}

// moveDamagedAside moves every file in store that a backup would stop at,
// except the ones just placed, to the same path in aside.
func moveDamagedAside(store, aside string, placed map[string]bool) ([]string, error) {
	if _, err := os.Stat(store); errors.Is(err, fs.ErrNotExist) {
		return nil, nil // the server never stored a file
	}
	var moved []string
	err := eachFile(store, func(p, rel string) error {
		if placed[rel] || holdsItsHash(p, rel) {
			return nil
		}
		dst := filepath.Join(aside, rel)
		for n := 1; ; n++ { // one kept by an earlier restore stays
			if _, err := os.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
				break
			} else if err != nil {
				return err
			}
			dst = fmt.Sprintf("%s.%d", filepath.Join(aside, rel), n)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		if err := os.Rename(p, dst); err != nil {
			return fmt.Errorf("move a damaged file aside: %w", err)
		}
		moved = append(moved, dst)
		return nil
	})
	return moved, err
}

// eachFile calls fn with the path of every file under dir, whole and relative.
func eachFile(dir string, fn func(path, rel string) error) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		return fn(p, rel)
	})
}

// holdsItsHash reports whether path is a file that can be read whole, whose
// content has the SHA-256 its place in the storage, rel, says.
func holdsItsHash(path, rel string) bool {
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return checkFileName(filesDir+"sha256/"+filepath.ToSlash(rel), hex.EncodeToString(h.Sum(nil))) == nil
}
