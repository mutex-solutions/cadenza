//go:build !unix

package cli

import "io/fs"

// onlyOurs can't tell here. The key helper doesn't run on such a system, so no
// program gets a key.
func onlyOurs(fs.FileInfo) bool { return true }
