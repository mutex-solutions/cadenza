package files

import (
	"slices"
	"sync"
)

// ownerLocks keeps a quota lock only while someone holds or waits for it.
type ownerLocks struct {
	mu     sync.Mutex
	active map[string]*ownerLock
}

type ownerLock struct {
	taken chan struct{}
	refs  int // guarded by ownerLocks.mu
}

func (l *ownerLocks) lock(owner string) func() {
	l.mu.Lock()
	if l.active == nil {
		l.active = make(map[string]*ownerLock)
	}
	room := l.active[owner]
	if room == nil {
		room = &ownerLock{taken: make(chan struct{}, 1)}
		l.active[owner] = room
	}
	// Count the waiter before letting the holder remove the entry.
	room.refs++
	l.mu.Unlock()

	room.taken <- struct{}{}
	return func() {
		<-room.taken
		l.mu.Lock()
		room.refs--
		if room.refs == 0 {
			delete(l.active, owner)
		}
		l.mu.Unlock()
	}
}

// Take each account once in ID order, even for sends in opposite directions.
func (l *ownerLocks) lockAll(owners []string) func() {
	if len(owners) == 1 {
		return l.lock(owners[0])
	}
	ids := slices.Clone(owners)
	slices.Sort(ids)
	var unlock []func()
	for _, id := range slices.Compact(ids) {
		unlock = append(unlock, l.lock(id))
	}
	return func() {
		for _, release := range slices.Backward(unlock) {
			release()
		}
	}
}
