package cli

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/filelock"
)

const (
	keyRunPrefix = "run-"    // the folder of one command
	keyRunLock   = "lock"    // held in it for as long as the command lives
	keyRunAge    = time.Hour // when one that nobody holds is a dead command's
)

// keyFolder is where a program with a key finds its files: in this person's
// own folder and never in the shared one for temporary files, where anybody
// could put a file of theirs at a path the program still knows once ours is
// gone.
func (a *App) keyFolder() (string, error) {
	config, err := a.configDir()
	if err != nil {
		return "", err
	}
	if config, err = filepath.Abs(config); err != nil { // the program may be in another folder
		return "", kernel.Unavailable("can't find the current folder")
	}
	dir := filepath.Join(config, "key-use")
	for _, d := range []string{config, dir} {
		if os.MkdirAll(d, 0o700) != nil {
			return "", kernel.Unavailable("can't make the folder %s", d)
		}
		i, err := os.Lstat(d)
		if err != nil || !i.IsDir() || !onlyOurs(i) {
			return "", kernel.Conflict("the folder %s is a link, somebody else's, or one others can write to", d).
				WithFix("ask your human to make it a folder of this user that nobody else can write to, for example with `chmod 700`")
		}
	}
	return dir, nil
}

// sweepKeyRuns removes what killed commands left in folder.
func sweepKeyRuns(folder string) {
	entries, _ := os.ReadDir(folder)
	for _, e := range entries {
		i, err := e.Info()
		if err != nil || !strings.HasPrefix(e.Name(), keyRunPrefix) || time.Since(i.ModTime()) < keyRunAge {
			continue
		}
		run := filepath.Join(folder, e.Name())
		lock, err := filelock.Try(filepath.Join(run, keyRunLock))
		if err != nil {
			continue // its command lives
		}
		_ = os.RemoveAll(run)
		lock.Close()
	}
}
