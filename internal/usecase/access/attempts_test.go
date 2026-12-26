package access

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestAttemptsDropOnlyExpiredWindowsWhenFull(t *testing.T) {
	clock := kernel.NewFakeClock(time.Unix(1_000_000, 0))
	a := newAttempts(clock)
	a.take("live", maxTracked)
	a.take("live", maxTracked)
	clock.Advance(attemptWindow / 2)
	for i := range maxTracked {
		a.take(fmt.Sprintf("old-%d", i), maxTracked)
	}
	clock.Advance(attemptWindow/2 + time.Second) // "live" expired; the old-* keys are still current
	a.take("live-again", maxTracked)
	a.take("live-again", maxTracked)
	a.take("trigger", maxTracked)
	if a.current("live-again").n < 2 {
		t.Fatal("a live window was wiped when the map filled")
	}
	if a.current("old-7").n < 1 {
		t.Fatal("current windows were dropped along with expired ones")
	}
	if _, ok := a.seen["live"]; ok {
		t.Fatal("an expired window survived eviction")
	}
}

func TestSourceKeyGroupsIPv6By64(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.20":                "192.168.1.20",
		"::ffff:10.0.0.3":             "10.0.0.3",
		"fd00:1:2:3:aaaa:bbbb:cccc:1": "fd00:1:2:3::/64",
		"fd00:1:2:3::9":               "fd00:1:2:3::/64",
		"not-an-ip":                   "not-an-ip",
	} {
		if got := sourceKey(in); got != want {
			t.Errorf("sourceKey(%q) = %q, want %q", in, got, want)
		}
	}
}
