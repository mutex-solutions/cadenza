//go:build !(linux || darwin || freebsd || openbsd || netbsd || dragonfly)

package cli

import "os"

// Windows locks file ranges, not directories. Keep the shared lock outside
// the download folder so it never competes with a downloaded name.
func tryDownloadLock(_ string) (*os.File, error) {
	return tryDownloadCacheLock()
}
