//go:build !unix

package caller

import "os"

func inherited(int) *os.File { return nil }
