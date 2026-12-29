//go:build !unix

package pace

import "time"

var began = time.Now()

// used is the time that passed: off Unix the processor time is not read.
func used() time.Duration { return time.Since(began) }
