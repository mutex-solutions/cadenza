package sharing

import (
	"context"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type sourceChecks struct {
	mu       sync.Mutex
	silence  map[sourceAddress]time.Time
	checking map[sourceAddress]chan struct{}
}

type sourceAddress struct {
	owner kernel.OwnerID
	host  string
}

// wait lets only one automatic check try an address until it answers. A
// person never waits here. Different copies can have different keys there.
func (l *sourceChecks) wait(ctx context.Context, address sourceAddress, clock kernel.Clock) (func(), error) {
	for {
		l.mu.Lock()
		if until, ok := l.silence[address]; ok && clock.Now().Before(until) {
			l.mu.Unlock()
			return nil, kernel.Unavailable("the source hasn't answered yet")
		}
		done := l.checking[address]
		if done == nil {
			if l.checking == nil {
				l.checking = map[sourceAddress]chan struct{}{}
			}
			done = make(chan struct{})
			l.checking[address] = done
			l.mu.Unlock()
			return func() { l.mu.Lock(); defer l.mu.Unlock(); delete(l.checking, address); close(done) }, nil
		}
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-done:
		}
	}
}

func (l *sourceChecks) heard(address sourceAddress, answered bool, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if answered {
		delete(l.silence, address)
		return
	}
	for a, until := range l.silence {
		if !now.Before(until) {
			delete(l.silence, a)
		}
	}
	if l.silence == nil {
		l.silence = map[sourceAddress]time.Time{}
	}
	l.silence[address] = now.Add(silentFor)
}
