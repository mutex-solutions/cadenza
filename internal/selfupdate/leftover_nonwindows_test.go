//go:build !windows

package selfupdate

import "testing"

func fixtureBelongsToUser(*testing.T, string) bool { return true }
