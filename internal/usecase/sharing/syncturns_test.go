package sharing

import (
	"slices"
	"testing"
)

func TestAccountThatWaitedLongestGoesFirst(t *testing.T) {
	turns := newSyncTurns()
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
