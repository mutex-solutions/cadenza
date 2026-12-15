package backup

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// DefaultMaxBytes bounds what a restore unpacks when Target.MaxBytes is 0:
// a damaged or hostile archive cannot fill the disk past it.
const DefaultMaxBytes = 1 << 40

// errSpaceUnknown means the platform cannot tell the free space; the
// check is then skipped.
var errSpaceUnknown = errors.New("free space unknown on this platform")

// measure reads the archive's headers and returns the bytes its entries
// unpack to, and how many of those are the database.
func measure(file string) (total, database int64, err error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, 0, fmt.Errorf("%s is not a Cadenza backup: %w", file, err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return total, database, nil
		}
		if err != nil {
			return 0, 0, fmt.Errorf("read the backup: %w", err)
		}
		total += h.Size
		if strings.HasPrefix(h.Name, databaseDir) {
			database += h.Size
		}
	}
}

// checkSpace refuses a restore larger than limit, or one that does not fit
// in free bytes: the archive unpacks once, and the database is copied once
// more into place.
func checkSpace(total, database, limit int64, free uint64, freeErr error) error {
	if limit <= 0 {
		limit = DefaultMaxBytes
	}
	if total > limit {
		return fmt.Errorf("the backup unpacks to %d bytes, more than the %d this restore allows", total, limit)
	}
	if errors.Is(freeErr, errSpaceUnknown) {
		return nil
	}
	if freeErr != nil {
		return fmt.Errorf("check free space: %w", freeErr)
	}
	if need := uint64(total + database); need > free { //nolint:gosec // both are sums of non-negative tar sizes
		return fmt.Errorf("the restore needs %d bytes free in the data folder and %d are", need, free)
	}
	return nil
}
