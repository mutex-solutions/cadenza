// Package filelock locks a file for one process at a time. The system drops
// the lock when the process ends, however it ends, so none is ever left
// behind. The file itself stays: removing it would let two processes lock two
// files of the same name.
package filelock

import (
	"errors"
	"os"
)

// ErrLocked means somebody else holds the lock.
var ErrLocked = errors.New("locked by another process")

// Try locks the file at path, which it makes when missing, or fails with
// ErrLocked at once. Closing the file releases the lock.
func Try(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // the caller names a file of its own
	if err != nil {
		return nil, err
	}
	if err := try(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
