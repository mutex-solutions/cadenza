//go:build !(linux || darwin || freebsd || openbsd || netbsd || dragonfly || windows)

package filelock

import "os"

// try always succeeds where the platform has no advisory file locks: the
// one-server rule is then up to the operator (https://mutex.solutions/docs/cadenza/self-host/upgrading/).
func try(*os.File) error { return nil }
