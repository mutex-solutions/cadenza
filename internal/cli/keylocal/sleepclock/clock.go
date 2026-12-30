// Package sleepclock measures elapsed time including system sleep.
package sleepclock

import (
	"math"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
)

// unreadable is what Awake says when the system doesn't tell: later than any
// deadline, so nothing goes on without a clock.
const unreadable = time.Duration(math.MaxInt64)

type clock struct{}

// NewClock is the computer's clock.
func NewClock() keylocal.Clock { return clock{} }

// Now is the time of day alone. Go would else compare two times by a clock
// that stands still while the computer sleeps and doesn't see it being set.
func (clock) Now() time.Time { return time.Now().Round(0) }

// Awake is the time since the computer started, with the time it slept.
func (clock) Awake() time.Duration { return sinceStart() }
