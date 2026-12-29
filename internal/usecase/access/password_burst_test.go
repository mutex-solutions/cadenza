package access_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// gatheredStore lets nobody past reading the account until all of them did.
type gatheredStore struct {
	access.Store
	all *sync.WaitGroup
}

func (s gatheredStore) Account(ctx context.Context, id kernel.OwnerID) (*access.Account, error) {
	a, err := s.Store.Account(ctx, id)
	s.all.Done()
	s.all.Wait()
	return a, err
}

// Wrong passwords sent at once from many addresses count one after the other:
// no more are checked than would be if they came in turn.
func TestPasswordBackoffHoldsForABurst(t *testing.T) {
	const burst, checked = 60, 10
	e := newSigninEnv(t)
	var all, done sync.WaitGroup
	all.Add(burst)
	sg := access.NewSignin(access.SigninDeps{Store: gatheredStore{e.Store.Access(), &all}, Clock: e.Clock, Pub: e.Bus})
	var wrong, slowed atomic.Int32
	for i := range burst {
		done.Go(func() {
			c := browser()
			c.IP = fmt.Sprintf("198.51.100.%d", i+1)
			_, _, err := sg.PasswordLogin(ctx, c, "wrong horse battery")
			switch {
			case kernel.Is(err, kernel.KindUnauthorized):
				wrong.Add(1)
			case kernel.Is(err, kernel.KindRateLimited):
				slowed.Add(1)
			default:
				t.Errorf("a wrong password: %v", err)
			}
		})
	}
	done.Wait()
	if wrong.Load() != checked || slowed.Load() != burst-checked {
		t.Fatalf("%d passwords were checked and %d told to wait, want %d and %d", wrong.Load(), slowed.Load(), checked, burst-checked)
	}
}
