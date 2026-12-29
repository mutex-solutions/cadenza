//go:build !unix && !windows

package selfupdate

import "io/fs"

// Nothing here tells whose a file is or which processes run, so all stay.
func ownFile(string, fs.FileInfo) bool { return false }

func processEnded(int) bool { return false }
