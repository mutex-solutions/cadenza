package sqlite

import (
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/diskfull"
)

// leastRoom is what SQLite needs at least to open a database: its shared
// memory file is 32 KB and the first pages of the log come on top.
const leastRoom = 128 << 10

// whyNotOpen says of err, for which the database at path did not open, that
// its disk is full when that is the reason: SQLite itself tells only of a disk
// I/O error with a number. littleRoom reports whether a folder's disk has less
// than that many bytes left (diskfull.Under).
func whyNotOpen(path string, err error, littleRoom func(dir string, room uint64) bool) error {
	if path == ":memory:" || strings.HasPrefix(path, "file:") {
		return err
	}
	dir := filepath.Dir(path)
	if abs, aerr := filepath.Abs(dir); aerr == nil {
		dir = abs
	}
	if !sqlstore.IsFull(err) && !diskfull.Is(err) && (!sqlstore.IsFailingDisk(err) || !littleRoom(dir, leastRoom)) {
		return err
	}
	full := kernel.Unavailable("the disk that holds %s is full, so the database there can't be opened", dir).
		WithFix("make room on that disk, then start the server again")
	full.Err = err
	return full
}
