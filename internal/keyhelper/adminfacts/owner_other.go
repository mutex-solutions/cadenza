//go:build !unix

package adminfacts

import "io/fs"

// owner is unknown on a system the helper doesn't run on.
func owner(fs.FileInfo) (uid, gid uint32, known bool) { return 0, 0, false }
