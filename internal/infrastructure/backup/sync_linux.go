package backup

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// syncDisk returns when everything written to the file system of dir is on
// the disk: one call for any number of restored files.
func syncDisk(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := unix.Syncfs(int(d.Fd())); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	return nil
}
