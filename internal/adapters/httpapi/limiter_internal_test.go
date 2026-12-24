package httpapi

import (
	"strconv"
	"testing"
	"time"
)

type stepClock struct{ now time.Time }

func (c *stepClock) Now() time.Time { return c.now }

// A flood of new addresses is dropped again, but not by walking the whole
// table on every call.
func TestLimiterSweepsOncePerWindow(t *testing.T) {
	c := &stepClock{now: time.Unix(1_800_000_000, 0)}
	l := newLimiter(c)
	for i := range 10_001 {
		l.allow(strconv.Itoa(i), 1)
	}
	first := l.swept
	if first.IsZero() {
		t.Fatal("a full table was not swept")
	}
	c.now = c.now.Add(limitWindow / 2)
	l.allow("new", 1)
	if l.swept != first {
		t.Fatal("swept twice in one window")
	}
	c.now = c.now.Add(limitWindow / 2)
	l.allow("later", 1)
	if n := len(l.counts); n != 2 {
		t.Fatalf("%d windows left, want the 2 still running", n)
	}
}
