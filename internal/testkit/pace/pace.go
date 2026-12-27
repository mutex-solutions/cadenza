// Package pace gives tests that measure time the room their build needs.
package pace

import "time"

// Within is the limit d for a plain build. The race detector makes code that
// walks bytes several times slower, and shared build machines are slow, too.
func Within(d time.Duration) time.Duration { return d * factor }
