package store

import (
	"context"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SQLite must examine every accepted copy to count them on the first page.
// While one query runs, group callers waiting for the next one. Seal that
// group before starting its query: nobody gets a snapshot from before they
// asked, even if a copy was removed while the previous query ran.
type copyReads struct {
	mu   sync.Mutex
	last map[copyPage]*copyRead
}

type copyPage struct {
	owner kernel.OwnerID
	limit int
}

type copyRead struct {
	started bool
	done    chan struct{}
	rows    []sharedRow
	ok      bool
}

func (a libraryStore) firstCopies(ctx context.Context, owner kernel.OwnerID, limit int, fn func(sharedRow) bool) error {
	q := &a.s.copies
	key := copyPage{owner, limit}
	q.mu.Lock()
	prev := q.last[key]
	if prev != nil && !prev.started {
		q.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-prev.done:
		}
		if !prev.ok {
			// A cancelled reader must not cancel anyone else's page.
			return a.readShares(ctx, owner, nil, limit, fn)
		}
		for _, r := range prev.rows {
			if !fn(r) {
				break
			}
		}
		return nil
	}
	if q.last == nil {
		q.last = make(map[copyPage]*copyRead)
	}
	this := &copyRead{started: prev == nil, done: make(chan struct{})}
	q.last[key] = this
	q.mu.Unlock()
	defer func() {
		q.mu.Lock()
		if q.last[key] == this {
			delete(q.last, key)
		}
		q.mu.Unlock()
		close(this.done)
	}()
	if prev != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-prev.done:
		}
		q.mu.Lock()
		this.started = true
		q.mu.Unlock()
	}
	err := a.readShares(ctx, owner, nil, limit, func(r sharedRow) bool {
		if prev != nil {
			this.rows = append(this.rows, r)
		}
		return fn(r)
	})
	this.ok = err == nil
	return err
}
