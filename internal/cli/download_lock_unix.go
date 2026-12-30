//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package cli

import (
	"errors"
	"os"
	"syscall"

	"github.com/mutex-solutions/cadenza/internal/pkg/filelock"
)

// Lock the directory itself so aliases share a lock and no name is reserved for it.
func tryDownloadLock(dir string) (*os.File, error) {
	f, err := os.Open(dir)
	if errors.Is(err, os.ErrPermission) {
		return tryDownloadCacheLock()
	}
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, filelock.ErrLocked
		}
		if errors.Is(err, syscall.EOPNOTSUPP) || errors.Is(err, syscall.ENOSYS) {
			return tryDownloadCacheLock()
		}
		return nil, err
	}
	return f, nil
}
