//go:build !linux && !darwin

package memory

import "errors"

var errSystem = errors.New("the key helper does not run on this system")

// Harden refuses: the helper runs on Linux and macOS only.
func Harden() error { return errSystem }

func take(int) ([]byte, error) { return nil, errSystem }

func retire([]byte) {}
