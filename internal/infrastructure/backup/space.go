package backup

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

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
		if h.Size > math.MaxInt64-total {
			return 0, 0, errors.New("the backup says it unpacks to more than any disk holds: it is damaged")
		}
		total += h.Size
		if strings.HasPrefix(h.Name, databaseDir) {
			database += h.Size
		}
	}
}

// checkSpace refuses a restore that does not fit in free bytes: the archive
// unpacks once, and the database is copied once more into place. Free space
// is the only bound: a fixed one would refuse the backup of a large server.
func checkSpace(total, database int64, free uint64, freeErr error) error {
	if errors.Is(freeErr, errSpaceUnknown) {
		return nil
	}
	if freeErr != nil {
		return fmt.Errorf("check free space: %w", freeErr)
	}
	if need := uint64(total) + uint64(database); need > free { //nolint:gosec // both are sums of non-negative tar sizes
		return fmt.Errorf("the restore needs %d bytes free in the data folder and %d are", need, free)
	}
	return nil
}
