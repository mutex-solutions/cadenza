//go:build !unix

package harness

import "time"

// processCPU is not measured off Unix; CPU per call reports zero there.
func processCPU() time.Duration { return 0 }
