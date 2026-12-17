//go:build !(linux || darwin || freebsd || openbsd || netbsd || dragonfly || windows)

package sqlite

import "os"

// lockFile is a no-op where the platform has no advisory file locks: the
// one-server rule is then up to the operator (https://mutex.solutions/docs/cadenza/self-host/upgrading/).
func lockFile(*os.File) error { return nil }
