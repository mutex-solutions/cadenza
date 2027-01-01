// What an account uses is worked out from all it stores, which takes a while
// for a large one. Callers who wait for it at the same moment share one
// reading, and the files of one change are checked against one.

package account

import (
	"context"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// usage is what the account stores, read after the call.
func (s *Service) usage(ctx context.Context, id kernel.OwnerID) (Usage, error) {
	return s.used.read(ctx, id, func(ctx context.Context) (Usage, error) { return s.d.Store.Usage(ctx, id) })
}

// allUsage is usage of every account. Callers share the map: nobody changes it.
func (s *Service) allUsage(ctx context.Context) (map[kernel.OwnerID]Usage, error) {
	return s.allUsed.read(ctx, "", s.d.Store.AllUsage)
}

// readings runs one reading of a key at a time. Whoever asks while one runs
// waits for the next, which starts after they asked and so has all they stored.
type readings[T any] struct {
	mu   sync.Mutex
	last map[kernel.OwnerID]*reading[T]
}

type reading[T any] struct {
	started bool // guarded by readings.mu
	done    chan struct{}
	value   T
	err     error
	// left is set when the caller who ran it gave up: the others read again.
	left bool
}

func (r *readings[T]) read(ctx context.Context, key kernel.OwnerID, from func(context.Context) (T, error)) (T, error) {
	for {
		r.mu.Lock()
		before := r.last[key]
		if before != nil && !before.started {
			r.mu.Unlock()
			select {
			case <-before.done:
			case <-ctx.Done():
				var none T
				return none, ctx.Err()
			}
			if before.left {
				continue
			}
			return before.value, before.err
		}
		next := &reading[T]{done: make(chan struct{})}
		if r.last == nil {
			r.last = map[kernel.OwnerID]*reading[T]{}
		}
		r.last[key] = next
		r.mu.Unlock()
		r.run(ctx, key, before, next, from)
		return next.value, next.err
	}
}

// run does next once the reading before it is over.
func (r *readings[T]) run(ctx context.Context, key kernel.OwnerID, before, next *reading[T], from func(context.Context) (T, error)) {
	next.left = true // also when from panics
	defer func() {
		r.mu.Lock()
		next.started = true
		if r.last[key] == next {
			delete(r.last, key)
		}
		r.mu.Unlock()
		close(next.done)
	}()
	if before != nil {
		select {
		case <-before.done:
		case <-ctx.Done():
			next.err = ctx.Err()
			return
		}
	}
	r.mu.Lock()
	next.started = true
	r.mu.Unlock()
	next.value, next.err = from(ctx)
	next.left = ctx.Err() != nil
}

type changeKey struct{}

// changeRoom is what the account used when a change first asked.
type changeRoom struct {
	read bool
	most int64 // MostBytes then, and used, both without the change's own files
	used Usage
}

// OneChange makes the checks of one change's files, one after the other with
// the context it returns, share a reading of what the account uses (files.Quota).
func (s *Service) OneChange(ctx context.Context) context.Context {
	return context.WithValue(ctx, changeKey{}, &changeRoom{})
}

// fits reports that check finds room by the change's earlier reading, with all
// others stored since then counted in full, whether it is used or not. If it
// doesn't, only a new reading can tell.
func (c *changeRoom) fits(most int64, check func(Usage) error) bool {
	if c == nil || !c.read {
		return false
	}
	u, since := c.used, max(0, most-c.most)
	u.Bytes, u.KeptBytes = u.Bytes+since, u.KeptBytes+since
	return check(u) == nil
}
