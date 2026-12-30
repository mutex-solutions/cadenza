package sleepclock_test

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/sleepclock"
)

// A time that carries Go's own clock is compared by it, and that one stands
// still while the computer sleeps.
func TestTheTimeOfDayIsNothingElse(t *testing.T) {
	if now := sleepclock.NewClock().Now(); now != now.Round(0) || time.Since(now).Abs() > time.Minute {
		t.Errorf("now is %v", now)
	}
}

// Where the helper runs the system says how long, and it goes on.
func TestAwakeCanBeRead(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the helper doesn't run here")
	}
	c := sleepclock.NewClock()
	first := c.Awake()

	if d := c.Awake() - first; first <= 0 || first > 10*365*24*time.Hour || d < 0 || d > time.Minute {
		t.Errorf("awake for %v, and %v more", first, d)
	}
}

// The system's own file has the time since the start, sleep included.
func TestAwakeCountsFromTheStartOfTheComputer(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has the file to compare with")
	}
	c := sleepclock.NewClock()
	before := c.Awake()
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		t.Fatal(err)
	}
	after := c.Awake()
	seconds, err := strconv.ParseFloat(strings.Fields(string(raw))[0], 64)
	if err != nil {
		t.Fatal(err)
	}
	up, near := time.Duration(seconds*float64(time.Second)), 20*time.Millisecond // the file rounds
	if up < before-near || up > after+near {
		t.Errorf("%v to %v, and the system says %v", before, after, up)
	}
}
