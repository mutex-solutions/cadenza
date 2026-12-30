package diskfull

import (
	"errors"

	"golang.org/x/sys/windows"
)

// Is reports whether err is the system's own word for a full disk.
func Is(err error) bool { return errors.Is(err, windows.ERROR_DISK_FULL) }

// Under reports whether the drive of dir has less than room bytes left. It
// says no when it can't tell.
func Under(dir string, room uint64) bool {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return false
	}
	var free uint64
	return windows.GetDiskFreeSpaceEx(name, &free, nil, nil) == nil && free < room
}
