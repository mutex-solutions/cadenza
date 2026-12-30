package keyuse

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// computer is one computer under its lock: its identity, or nil, and its open
// requests, settled at now and stored that way.
type computer struct {
	Repo
	Computer
	now    time.Time
	helper *keydomain.Helper
	open   []*keydomain.Request
}

// locked runs fn on a computer whose requests are settled, in one transaction
// that holds its lock. What fn refuses goes back to the caller and leaves what
// was stored so far; an error of fn undoes everything.
func (s *Service) locked(ctx context.Context, m Computer, fn func(c *computer) (refused, err error)) error {
	return s.lockedAfter(ctx, m, nothingFirst, fn)
}

func nothingFirst(Repo) error { return nil }

// lockedAfter is locked for a call that needs something else first, in the
// same transaction and before the computer's lock.
func (s *Service) lockedAfter(ctx context.Context, m Computer, first func(Repo) error, fn func(c *computer) (refused, err error)) error {
	var refused error
	err := s.store.InTx(ctx, func(r Repo) error {
		if err := first(r); err != nil {
			return err
		}
		c, err := s.settled(ctx, r, m)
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

// signedIn looks again whether the person who gives something is still signed
// in, under the lock that every end of a sign-in takes: it ends before, and
// they give nothing, or after, and takes back what they gave.
func (s *Service) signedIn(ctx context.Context, p Person) func(Repo) error {
	return func(r Repo) error {
		if err := r.LockOwner(ctx, p.Owner); err != nil {
			return err
		}
		return r.CheckSignIn(ctx, p.SignIn, s.clock.Now())
	}
}

// settled takes the computer's lock and settles its requests. The time is
// read once the lock is held: waiting for it can take a while.
func (s *Service) settled(ctx context.Context, r Repo, m Computer) (*computer, error) {
	if err := r.LockRequests(ctx, m.Owner, m.MachineID); err != nil {
		return nil, err
	}
	c := &computer{Repo: r, Computer: m, now: s.clock.Now()}
	h, err := r.KeyHelper(ctx, m.Owner, m.MachineID)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	if c.open, err = r.OpenKeyRequests(ctx, m.Owner, m.MachineID); err != nil {
		return nil, err
	}
	if h == nil && len(c.open) > 0 {
		return nil, kernel.Internal(nil, "a request for a key without its computer's identity")
	}
	c.helper = h
	return c, c.settle(ctx)
}

// stands reports whether settling the computer's requests would change none.
// It stores nothing and holds no lock.
func (s *Service) stands(ctx context.Context, m Computer) (bool, error) {
	open, err := s.store.OpenKeyRequests(ctx, m.Owner, m.MachineID)
	if err != nil || len(open) == 0 {
		return err == nil, err
	}
	h, err := s.store.KeyHelper(ctx, m.Owner, m.MachineID)
	if err != nil {
		return false, err
	}
	now := s.clock.Now()
	for _, q := range open {
		live, err := s.store.SessionLiveSince(ctx, m.Owner, q.SessionID, time.Time{})
		if err != nil {
			return false, err
		}
		if q.Settle(h, live, now); !q.Open() {
			return false, nil
		}
	}
	return true, nil
}

// settle closes and stores what may not go on.
func (c *computer) settle(ctx context.Context) error {
	open := c.open[:0:0]
	for _, q := range c.open {
		live, err := c.SessionLiveSince(ctx, c.Owner, q.SessionID, time.Time{})
		if err != nil {
			return err
		}
		if q.Settle(c.helper, live, c.now); q.Open() {
			open = append(open, q)
		} else if err := c.SaveKeyRequest(ctx, q); err != nil {
			return err
		}
	}
	c.open = open
	return nil
}
