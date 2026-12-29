package main

import (
	"testing"
	"time"
)

// seenTelling is one look at a server: how much it has told, and when its last event was.
type seenTelling struct {
	told      int64
	event, at time.Duration
}

// The old server may be stopped only when a new version can't be waiting to be
// told any more: else the next server tells it, which looks like a change.
func TestAServerHasToldAllAfterALullWithoutEvents(t *testing.T) {
	start := time.UnixMilli(1_000_000)
	at := func(d time.Duration) time.Time { return start.Add(d) }
	for name, c := range map[string]struct {
		looks []seenTelling
		over  bool
	}{
		"the first look":        {[]seenTelling{{4, -time.Hour, 0}}, false},
		"quiet for a lull":      {[]seenTelling{{4, -time.Hour, 0}, {4, -time.Hour, lull}}, true},
		"not yet a lull":        {[]seenTelling{{4, -time.Hour, 0}, {4, -time.Hour, lull - 1}}, false},
		"told in between":       {[]seenTelling{{4, -time.Hour, 0}, {5, -time.Hour, lull}}, false},
		"quiet again":           {[]seenTelling{{4, -time.Hour, 0}, {5, -time.Hour, lull}, {5, -time.Hour, 2 * lull}}, true},
		"a new version waits":   {[]seenTelling{{4, 0, 0}, {4, lull / 2, lull}}, false},
		"it was kept to itself": {[]seenTelling{{4, 0, 0}, {4, lull / 2, lull + lull/2}}, true},
	} {
		var tell telling
		over := false
		for _, l := range c.looks {
			over = tell.over(l.told, at(l.event), at(l.at))
		}
		if over != c.over {
			t.Errorf("%s: over is %v", name, over)
		}
	}
}
