//go:build !linux && !darwin

package memory

import "errors"

var errSystem = errors.New("Keys for agents need Linux or macOS.")

// Harden refuses: the helper runs on Linux and macOS only.
func Harden() error { return errSystem }

func take(int) ([]byte, error) { return nil, errSystem }

func retire([]byte) {}
