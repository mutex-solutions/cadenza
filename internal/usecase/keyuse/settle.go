package keyuse

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// computer is one computer under its lock: its helper, or nil, and its open
// requests, settled at now.
type computer struct {
	Repo
	owner  kernel.OwnerID
	id     string
	now    time.Time
	helper *keydomain.Helper
	open   []*keydomain.Request
}

// locked runs fn on a computer whose requests are settled, in one transaction
// that holds its lock. What fn refuses goes back to the caller and leaves what
// was stored so far; an error of fn undoes everything.
func (s *Service) locked(ctx context.Context, owner kernel.OwnerID, machineID string, fn func(c *computer) (refused, err error)) error {
	var refused error
	err := s.store.InTx(ctx, func(r Repo) error {
		c, err := s.settled(ctx, r, owner, machineID)
		if err != nil {
			return err
		}
		refused, err = fn(c)
		return err
	})
	if err != nil {
		return err
	}
	return refused
}

// settled takes the computer's lock and settles its requests. The time is
// read once the lock is held: waiting for it can take a while.
func (s *Service) settled(ctx context.Context, r Repo, owner kernel.OwnerID, machineID string) (*computer, error) {
	if err := r.LockRequests(ctx, owner, machineID); err != nil {
		return nil, err
	}
	c := &computer{Repo: r, owner: owner, id: machineID, now: s.clock.Now()}
	h, err := r.KeyHelper(ctx, owner, machineID)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	if c.open, err = r.OpenKeyRequests(ctx, owner, machineID); err != nil {
		return nil, err
	}
	if h == nil && len(c.open) > 0 {
		return nil, kernel.Internal(nil, "a request for a key without its computer's helper")
	}
	c.helper = h
	changed, err := c.settle(ctx)
	if err == nil && changed {
		err = c.save(ctx)
	}
	return c, err
}

// settle closes, or tells to stop, what may not go on. The caller saves it.
func (c *computer) settle(ctx context.Context) (changed bool, err error) {
	for _, q := range c.open {
		live, err := c.SessionLiveSince(ctx, c.owner, q.SessionID, time.Time{})
		if err != nil {
			return false, err
		}
		before := q.State
		q.Settle(c.helper, live, c.now)
		changed = changed || q.State != before
	}
	return changed, nil
}

// save stores the helper and the requests that were open, and forgets those
// that are not any more.
func (c *computer) save(ctx context.Context) error {
	open := c.open[:0:0]
	for _, q := range c.open {
		if err := c.SaveKeyRequest(ctx, q); err != nil {
			return err
		}
		if q.Open() {
			open = append(open, q)
		}
	}
	c.open = open
	if c.helper == nil {
		return nil // what is left of the computer is over
	}
	return c.SaveKeyHelper(ctx, c.helper)
}

// request finds one of the computer's requests, as it is under the lock. An
// open one is the one of c.open, so that save stores what is done to it.
func (c *computer) request(ctx context.Context, id string) (*keydomain.Request, error) {
	for _, q := range c.open {
		if q.ID == id {
			return q, nil
		}
	}
	return c.KeyRequest(ctx, c.owner, id)
}
