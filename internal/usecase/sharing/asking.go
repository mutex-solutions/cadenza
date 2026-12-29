package sharing

import (
	"context"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// asksAtOnce is how many questions to sources one account has open at once.
// A source that is slow to answer holds a connection for each.
const asksAtOnce = 4

// HostAsksPerMinute leaves room for a connection checked every two seconds
// and a fresh check for each send whose answer was lost.
const HostAsksPerMinute = 60

func newAsking(clock kernel.Clock) asking {
	return asking{minute: newAccountWindow(clock, HostAsksPerMinute, time.Minute)}
}

// asking counts the open questions to sources by account.
type asking struct {
	minute *accountWindow
	mu     sync.Mutex
	by     map[kernel.OwnerID]*askSlots
}

type askSlots struct {
	free chan struct{}
	used int // by those who ask and those who wait
}

// enter waits until owner has fewer than asksAtOnce questions open. The caller
// calls leave when its own is answered.
func (a *asking) enter(ctx context.Context, owner kernel.OwnerID) (leave func(), err error) {
	if err := a.minute.take(owner); err != nil {
		return nil, err
	}
	a.mu.Lock()
	if a.by == nil {
		a.by = map[kernel.OwnerID]*askSlots{}
	}
	s := a.by[owner]
	if s == nil {
		s = &askSlots{free: make(chan struct{}, asksAtOnce)}
		a.by[owner] = s
	}
	s.used++
	a.mu.Unlock()
	gone := func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if s.used--; s.used == 0 {
			delete(a.by, owner)
		}
	}
	select {
	case s.free <- struct{}{}:
		return func() { <-s.free; gone() }, nil
	case <-ctx.Done():
		gone()
		return nil, kernel.Unavailable("nobody waits for the source's answer any more: %v", ctx.Err())
	}
}
