package sharing

import (
	"cmp"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	// syncSlots is how many lanes are updated at once, and laneSlots how many
	// of them may be one account's: the others stay free for everybody else.
	syncSlots = 4
	laneSlots = 2
)

// SyncLane is one account's copies on one host. They are updated one after
// another; HostID is "" for the copies this server holds.
type SyncLane struct {
	Owner  kernel.OwnerID
	HostID string
}

// syncPlace is the last copy a lane's turn looked at, as ListAutoSync's cursor.
type syncPlace struct {
	updated time.Time
	id      string
}

// syncTurns shares the automatic updates out between accounts and hosts: who
// waited longest goes first. It is kept in memory only.
type syncTurns struct {
	mu      sync.Mutex
	open    sync.WaitGroup
	n       int // turns so far
	running map[SyncLane]bool
	// owners and lanes hold the number of the last turn each got.
	owners map[kernel.OwnerID]int
	lanes  map[SyncLane]int
	places map[SyncLane]syncPlace // of lanes that stopped before their end
}

func newSyncTurns() *syncTurns {
	return &syncTurns{running: map[SyncLane]bool{}, owners: map[kernel.OwnerID]int{}, lanes: map[SyncLane]int{}, places: map[SyncLane]syncPlace{}}
}

// order puts the lanes with due copies in the order of their turns: first one
// lane of each account, then a second one of each, and so on. Lanes still
// under way are left out, and lanes with nothing due are forgotten.
func (t *syncTurns) order(due []SyncLane) []SyncLane {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.forget(due)
	out := slices.DeleteFunc(slices.Clone(due), func(l SyncLane) bool { return t.running[l] })
	slices.SortStableFunc(out, func(a, b SyncLane) int { return cmp.Compare(t.lanes[a], t.lanes[b]) })
	round := make(map[SyncLane]int, len(out))
	seen := map[kernel.OwnerID]int{}
	for _, l := range out {
		round[l] = seen[l.Owner]
		seen[l.Owner]++
	}
	slices.SortStableFunc(out, func(a, b SyncLane) int {
		return cmp.Or(cmp.Compare(round[a], round[b]), cmp.Compare(t.owners[a.Owner], t.owners[b.Owner]))
	})
	return out
}

// forget is called with mu held.
func (t *syncTurns) forget(due []SyncLane) {
	keep, owners := map[SyncLane]bool{}, map[kernel.OwnerID]bool{}
	for _, l := range due {
		keep[l], owners[l.Owner] = true, true
	}
	maps.DeleteFunc(t.lanes, func(l SyncLane, _ int) bool { return !keep[l] })
	maps.DeleteFunc(t.places, func(l SyncLane, _ syncPlace) bool { return !keep[l] })
	maps.DeleteFunc(t.owners, func(o kernel.OwnerID, _ int) bool { return !owners[o] })
}

// next is the index of the first waiting lane that may start now, -1 for none.
func (t *syncTurns) next(waiting []SyncLane) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.running) >= syncSlots {
		return -1
	}
	busy := map[kernel.OwnerID]int{}
	for l := range t.running {
		busy[l.Owner]++
	}
	return slices.IndexFunc(waiting, func(l SyncLane) bool { return busy[l.Owner] < laneSlots })
}

// run gives lane its turn in the background. How many copies it updated goes
// to updated once the lane's slot is free again.
func (t *syncTurns) run(lane SyncLane, turn func() int, updated chan<- int) {
	t.mu.Lock()
	t.n++
	t.running[lane], t.lanes[lane], t.owners[lane.Owner] = true, t.n, t.n
	t.mu.Unlock()
	t.open.Go(func() {
		n := turn()
		t.mu.Lock()
		delete(t.running, lane)
		t.mu.Unlock()
		updated <- n
	})
}

// place is where the lane's next turn starts.
func (t *syncTurns) place(lane SyncLane) syncPlace {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.places[lane]
}

// stopped notes where a turn ended; the zero place is the lane's end.
func (t *syncTurns) stopped(lane SyncLane, at syncPlace) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if at == (syncPlace{}) {
		delete(t.places, lane)
	} else {
		t.places[lane] = at
	}
}

// wait returns when no turn is under way.
func (t *syncTurns) wait() { t.open.Wait() }
