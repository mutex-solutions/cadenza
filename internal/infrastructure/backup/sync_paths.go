package backup

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

type restoreSync struct {
	goos string
	path func(string) error
}

func platformSync() restoreSync {
	return restoreSync{runtime.GOOS, syncPath}
}

func syncPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	// On Darwin Go requests F_FULLFSYNC for File.Sync.
	return errors.Join(f.Sync(), f.Close())
}

// syncPaths waits for the restored bytes, then both ends of each rename.
// A retry may keep a matching file whose previous flush failed.
func (flush restoreSync) syncPaths(from, dir string, placed map[string]bool, moved []string) error {
	if flush.goos != "darwin" {
		if len(placed) == 0 {
			return nil
		}
		return syncDisk(dir)
	}
	dir = filepath.Clean(dir)
	store := filepath.Join(dir, "sha256")
	aside := filepath.Join(dir, movedAsideDir)
	dirs := map[string]bool{dir: true, filepath.Dir(dir): true}
	note := func(folder string) {
		for !dirs[folder] {
			dirs[folder] = true
			folder = filepath.Dir(folder)
		}
	}
	for rel := range placed {
		dst := filepath.Join(store, rel)
		if err := flush.path(dst); err != nil {
			return err
		}
		note(filepath.Dir(dst))
		dirs[filepath.Dir(filepath.Join(from, rel))] = true
	}
	for _, dst := range moved {
		rel, err := filepath.Rel(aside, dst)
		if err != nil {
			return err
		}
		note(filepath.Dir(dst))
		note(filepath.Dir(filepath.Join(store, rel)))
	}
	// A child path is always longer than its parent.
	for _, path := range slices.SortedFunc(maps.Keys(dirs), func(a, b string) int { return len(b) - len(a) }) {
		if err := flush.path(path); err != nil {
			return err
		}
	}
	return nil
}
