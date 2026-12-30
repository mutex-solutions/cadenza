package sharing

import (
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestAccountThatWaitedLongestGoesFirst(t *testing.T) {
	turns := newSyncTurns(kernel.NewFakeClock(time.Unix(1, 0)))
	a1, a2, a3, b1 := SyncLane{"ana", "h1"}, SyncLane{"ana", "h2"}, SyncLane{"ana", "h3"}, SyncLane{"bao", "h4"}
	due := []SyncLane{a1, a2, a3, b1}
	updated := make(chan int, 1)
	turns.order(due)
	turns.run(a1, func() int { return 0 }, updated)
	<-updated
	if got, want := turns.order(due), []SyncLane{b1, a2, a3, a1}; !slices.Equal(got, want) {
		t.Fatalf("after ana's turn: %v, want %v", got, want)
	}
	turns.run(b1, func() int { return 0 }, updated)
	<-updated
	if got, want := turns.order(due), []SyncLane{a2, b1, a3, a1}; !slices.Equal(got, want) {
		t.Fatalf("after bao's turn: %v, want %v", got, want)
	}
}

// A lane is slow while it runs on long after its turn, and until it has had a
// turn that ended in time.
func TestSlowLaneWaitsWhileTwoRun(t *testing.T) {
	clock := kernel.NewFakeClock(time.Unix(1, 0))
	turns := newSyncTurns(clock)
	lane := func(name string) SyncLane { return SyncLane{kernel.OwnerID(name), name} }
	updated := make(chan int, 1)
	start := func(name string) (end func()) {
		done := make(chan struct{})
		turns.run(lane(name), func() int { <-done; return 0 }, updated)
		return func() { close(done); <-updated }
	}
	may := func(what, name string, want bool) {
		t.Helper()
		if got := turns.next([]SyncLane{lane(name)}) == 0; got != want {
			t.Errorf("%s: %s may start: %v, want %v", what, name, got, want)
		}
	}
	endC := start("c")
	clock.Advance(slowTurn - time.Second)
	endC()
	endA := start("a")
	clock.Advance(slowTurn)
	endA()
	endB, endD := start("b"), start("d")
	may("two run, both in their turn", "a", true)
	clock.Advance(slowTurn)
	may("two run on", "a", false)
	may("two run on", "c", true) // it ended in time
	if i := turns.next([]SyncLane{lane("a"), lane("new")}); i != 1 {
		t.Errorf("a new lane behind a slow one: %d, want 1", i)
	}
	endB()
	may("one runs on", "a", true)
	endA = start("a")
	may("a slow one runs again", "b", false)
	endA() // in time
	endB = start("b")
	may("a and c ended in time", "a", true)
	endB()
	endD()
}

func TestAutomaticCopyTimeAndSlowPlaces(t *testing.T) {
	var file FileSource
	file.Ref.Size = 100 << 20
	if got := autoCopyTime([]FileSource{file}); got != 15*time.Minute {
		t.Errorf("deadline %v", got)
	}
	clock := kernel.NewFakeClock(time.Unix(1, 0))
	turns := newSyncTurns(clock)
	turns.running[SyncLane{"ana", "one"}] = clock.Now().Add(-slowTurn)
	a, b := SyncLane{"ana", "two"}, SyncLane{"bao", "three"}
	turns.slow[a], turns.slow[b] = true, true
	if got := turns.next([]SyncLane{a, b}); got != 1 {
		t.Errorf("next slow lane %d, want 1", got)
	}
}
