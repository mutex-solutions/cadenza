//go:build !unix

package lifecycle

import "io/fs"

// owner is unknown on a system the helper doesn't run on.
func owner(fs.FileInfo) (uid uint32, known bool) { return 0, false }
