//go:build !linux && !darwin

package sleepclock

import "time"

// The helper doesn't run on other systems; there every request is refused.
func sinceStart() time.Duration { return unreadable }
