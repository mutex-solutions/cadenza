package sqlite

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// unfinishedSuffix names the file beside a database that says a restore began
// to change it and is not done. A restore ended at any moment between, even
// by a power cut, leaves it.
const unfinishedSuffix = ".restore-not-finished"

const unfinishedText = "A restore into this server is still running, or was cut off before everything was in place.\n" +
	"Run it again with the server stopped: cadenza-server restore <backup file> --force\n" +
	"This file goes away when a restore finishes. Versions up to v0.3.24 leave it there: if one of them did the\n" +
	"whole restore, delete this file.\n"

// checkRestoreFinished fails while a restore of the database at path is not
// finished.
func checkRestoreFinished(path string) error {
	_, err := os.Lstat(path + unfinishedSuffix)
	switch {
	case err == nil:
		return sqlstore.RestoreUnfinishedError()
	case errors.Is(err, fs.ErrNotExist):
		return nil
	}
	return fmt.Errorf("look for an unfinished restore: %w", err)
}

// markUnfinished writes the mark, on the disk before it returns. One that an
// earlier restore left stays as it is.
func markUnfinished(path string) error {
	mark := path + unfinishedSuffix
	f, err := os.OpenFile(mark, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("note that the restore is not finished: %w", err)
	}
	_, err = f.WriteString(unfinishedText)
	if err := errors.Join(err, f.Sync(), f.Close(), syncFolder(path)); err != nil {
		return fmt.Errorf("note that the restore is not finished: %w", errors.Join(err, os.Remove(mark)))
	}
	return nil
}

// unmark takes the mark away once the database's own place is on the disk.
func unmark(path string) error {
	if err := syncFolder(path); err != nil {
		return fmt.Errorf("write the restored database to the disk: %w", err)
	}
	if err := os.Remove(path + unfinishedSuffix); err != nil {
		return fmt.Errorf("everything is restored, but the note that it is not can't be removed: %w", err)
	}
	return nil
}

// syncFolder returns when the names in path's folder are on the disk. Windows
// has no such call.
func syncFolder(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
