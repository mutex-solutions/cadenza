package dataset

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// usedFile marks when a cached data set was last used.
const usedFile = "last-used"

// markUsed records that the data set in dir was used now.
func markUsed(dir string, now time.Time) error {
	return os.WriteFile(filepath.Join(dir, usedFile), []byte(now.UTC().Format(time.RFC3339)), 0o600)
}

// lastUsed is when the data set in dir was last used; a set never marked
// (or a build in progress) counts from when it was last written.
func lastUsed(dir string) (time.Time, error) {
	for _, f := range []string{usedFile, manifestFile, ""} {
		st, err := os.Stat(filepath.Join(dir, f))
		if err == nil {
			return st.ModTime(), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return time.Time{}, err
		}
	}
	return time.Time{}, os.ErrNotExist
}

// Prune removes cached data sets under dir not used for longer than unused,
// and leftovers of interrupted builds, so a cache that is saved and restored
// (CI) keeps only what recent runs need. It returns the names removed.
func Prune(dir string, unused time.Duration, now time.Time) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		used, err := lastUsed(path)
		if err != nil {
			return removed, err
		}
		if now.Sub(used) <= unused {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			return removed, err
		}
		removed = append(removed, e.Name())
	}
	return removed, nil
}
