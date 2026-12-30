package httpapi

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestSharingCallsPerAccount(t *testing.T) {
	clock := kernel.NewFakeClock(time.Unix(100, 0))
	a := API{limiter: newLimiter(clock)}
	for call, n := range map[string]int{"share-host-add": 20, "host-key-add": 20, "share-host-here": 20, "incoming-copy": 120, "incoming-copy-update": 120} {
		for i := range n {
			if err := a.AllowAccount("one", call); err != nil {
				t.Fatalf("%s #%d: %v", call, i+1, err)
			}
		}
		if err := a.AllowAccount("one", call); !kernel.Is(err, kernel.KindRateLimited) {
			t.Errorf("%s #%d: %v", call, n+1, err)
		}
		if err := a.AllowAccount("two", call); err != nil {
			t.Fatal(err)
		}
		clock.Advance(time.Minute)
		if err := a.AllowAccount("one", call); err != nil {
			t.Fatal(err)
		}
	}
}
