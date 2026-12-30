package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// keyFolder is how the folder of a computer's key identity is called.
var keyFolder = regexp.MustCompile(`^[0-9a-f]{20}$`)

// forgetKeys removes what "cadenza key" keeps below cadenza's own folder, and
// nothing else that lies there: the folder may be one that somebody named.
func forgetKeys(dir string) error {
	path := filepath.Join(dir, "agents")
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return nil // also a link: what it leads to isn't cadenza's
	}
	if err != nil {
		return err
	}
	agents, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer agents.Close()
	if now, err := agents.Stat("."); err != nil || !os.SameFile(now, info) {
		return err
	}
	entries, err := fs.ReadDir(agents.FS(), ".")
	if err != nil {
		return err
	}
	left := 0
	for _, e := range entries {
		if !e.IsDir() || !keyFolder.MatchString(e.Name()) {
			left++
			continue
		}
		if err := agents.RemoveAll(e.Name()); err != nil {
			return err
		}
	}
	if left == 0 {
		_ = os.Remove(path) // a leftover empty folder says nothing
	}
	return nil
}
