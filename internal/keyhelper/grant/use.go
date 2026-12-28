package grant

import (
	"context"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

const (
	maxGuests  = 40  // connections that have not shown the pass: 24 whose user the command doesn't know, and room for 16 it does
	maxRunning = 4   // requests at once
	maxUses    = 500 // requests of one grant
	maxStatus  = 999 // the server takes no higher one
)

type use struct {
	running chan struct{}

	mu                 sync.Mutex
	guests, uses, last int
}

// NewUse counts for one grant.
func NewUse() keyhelper.Use { return &use{running: make(chan struct{}, maxRunning)} }

func (u *use) Enter() (leave func(), ok bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.guests >= maxGuests {
		return nil, false
	}
	u.guests++
	return sync.OnceFunc(func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.guests--
	}), true
}

func (u *use) Start(ctx, lease context.Context) (done func(status int), err error) {
	select {
	case u.running <- struct{}{}:
	case <-lease.Done():
		return nil, lease.Err()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ticket, err := u.count(ctx, lease)
	if err != nil {
		<-u.running
		return nil, err
	}
	var once sync.Once
	return func(status int) {
		once.Do(func() {
			u.finish(ticket, status)
			<-u.running
		})
	}, nil
}

// count looks at both contexts again: with a place free and the leave over,
// the select above takes either.
func (u *use) count(ctx, lease context.Context) (ticket int, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := lease.Err(); err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if u.uses >= maxUses {
		return 0, keyhelper.ErrLimit
	}
	u.uses++
	u.last = 0
	return u.uses, nil
}

// finish lets only the newest request say how the last one ended.
func (u *use) finish(ticket, status int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if ticket == u.uses && status > 0 && status <= maxStatus {
		u.last = status
	}
}

func (u *use) Total() (uses, last int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.uses, u.last
}
