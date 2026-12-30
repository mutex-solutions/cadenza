package keyuse

import (
	"context"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	// keptClosed is how long a request that is over stays as history.
	keptClosed = 30 * 24 * time.Hour
	// resultOff is how a request ended that was open when the server started
	// with keys switched off.
	resultOff = keywire.Off
)

// PurgeRepo is what Purge and Reconcile need besides Repo. The Repo that
// Store.InTx hands out has it too.
type PurgeRepo interface {
	// ComputersWithOpenKeyRequests are those of every account.
	ComputersWithOpenKeyRequests(ctx context.Context) ([]Computer, error)
	// CloseOpenKeyRequests closes the open requests of every account and
	// deletes their sealed keys.
	CloseOpenKeyRequests(ctx context.Context, result string, at time.Time) error
	// DeleteClosedKeyRequests deletes the requests of every account that were
	// over before that moment, and says how many.
	DeleteClosedKeyRequests(ctx context.Context, before time.Time) (int, error)
}

// Purge settles every open request, which deletes the sealed keys of those
// that are over, and deletes requests that were over 30 days before now. It
// says how many it deleted. What can't be settled doesn't keep it from the
// rest. It decides nothing that the next call about a request wouldn't, and
// like every call it settles at the time it has once it holds the lock.
func (s *Service) Purge(ctx context.Context, now time.Time) (int, error) {
	unsettled := s.settleAll(ctx)
	deleted, err := s.PurgeHistory(ctx, now)
	return deleted, errors.Join(unsettled, err)
}

// PurgeHistory deletes requests closed more than 30 days ago. While keys are
// off the hourly sweep needs only this part: startup closed all requests.
func (s *Service) PurgeHistory(ctx context.Context, now time.Time) (int, error) {
	var deleted int
	err := s.purging(ctx, func(r PurgeRepo) (err error) {
		deleted, err = r.DeleteClosedKeyRequests(ctx, now.Add(-keptClosed))
		return err
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}

// Reconcile is for the start of a server, before its first call. With keys
// switched on it settles what the last run left open. With keys switched off
// it closes all of it at now: nothing would answer the computers any more.
func (s *Service) Reconcile(ctx context.Context, now time.Time, on bool) error {
	if on {
		return s.settleAll(ctx)
	}
	return s.purging(ctx, func(r PurgeRepo) error { return r.CloseOpenKeyRequests(ctx, resultOff, now) })
}

// settleAll settles each computer in a transaction of its own, so none waits
// for another's lock. It returns the first error, after trying them all.
func (s *Service) settleAll(ctx context.Context) error {
	var all []Computer
	err := s.purging(ctx, func(r PurgeRepo) (err error) {
		all, err = r.ComputersWithOpenKeyRequests(ctx)
		return err
	})
	for _, c := range all {
		if ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		if failed := s.settleOne(ctx, c); err == nil {
			err = failed
		}
	}
	return err
}

// errNothingOpen undoes a transaction that found nothing to settle.
var errNothingOpen = errors.New("no open request")

// settleOne settles one computer. If its requests ended since they were
// listed it leaves no trace, not even a lock: the account may be deleted.
func (s *Service) settleOne(ctx context.Context, c Computer) error {
	err := s.store.InTx(ctx, func(r Repo) error {
		if err := r.LockRequests(ctx, c.Owner, c.MachineID); err != nil {
			return err
		}
		open, err := r.OpenKeyRequests(ctx, c.Owner, c.MachineID)
		if err != nil {
			return err
		}
		if len(open) == 0 {
			return errNothingOpen
		}
		_, err = s.settled(ctx, r, c)
		return err
	})
	if errors.Is(err, errNothingOpen) {
		return nil
	}
	return err
}

func (s *Service) purging(ctx context.Context, fn func(PurgeRepo) error) error {
	return s.store.InTx(ctx, func(r Repo) error {
		p, ok := r.(PurgeRepo)
		if !ok {
			return kernel.Internal(nil, "this storage can't purge requests for keys")
		}
		return fn(p)
	})
}
