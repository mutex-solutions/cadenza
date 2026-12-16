package postgres

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// hookStore wraps the account store so a test can hold every transaction at
// its invite count until the others have counted too.
type hookStore struct {
	account.Store
	afterCount func(n int64)
}

func (h *hookStore) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return h.Store.InTx(ctx, func(r account.Repo) error {
		return fn(&hookRepo{Repo: r, afterCount: h.afterCount})
	})
}

type hookRepo struct {
	account.Repo
	afterCount func(n int64)
}

func (r *hookRepo) CountInvitesSince(ctx context.Context, by kernel.OwnerID, since time.Time) (int64, error) {
	n, err := r.Repo.CountInvitesSince(ctx, by, since)
	if r.afterCount != nil {
		r.afterCount(n)
	}
	return n, err
}

// Concurrent invites from one account must not all pass the daily limit: the
// account lock serializes the count and insert on Postgres.
func TestConcurrentInvitesRespectTheDailyLimit(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hs := &hookStore{Store: st.Account()}
	svc := account.NewService(account.Deps{Store: hs, Settings: st.Settings(), Clock: kernel.NewFakeClock(time.Now()),
		Config: account.Config{ModeEnv: account.ModePublic, PublicURL: "https://cadenza.test", InvitesPerDay: 1}})
	if err := svc.Load(ctx); err != nil {
		t.Fatal(err)
	}
	owner, err := svc.Create(ctx, account.NewAccount{Email: "owner@acme.dev"})
	if err != nil {
		t.Fatal(err)
	}
	const calls = 12
	hs.afterCount = countBarrier(calls)
	errs := runInvites(ctx, svc, owner.ID, calls)
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d invites passed a limit of 1: %v", ok, errs)
	}
	if n, err := st.Account().CountInvitesSince(ctx, owner.ID, time.Now().Add(-24*time.Hour)); err != nil || n != 1 {
		t.Fatalf("stored invites = %d, %v", n, err)
	}
}

// countBarrier holds every transaction that counted zero invites until all
// have counted (or wait briefly, when the account lock serializes them).
func countBarrier(calls int) func(int64) {
	var arrived atomic.Int32
	release := make(chan struct{})
	return func(n int64) {
		if n != 0 {
			return
		}
		if int(arrived.Add(1)) == calls {
			close(release)
			return
		}
		select {
		case <-release:
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func runInvites(ctx context.Context, svc *account.Service, owner kernel.OwnerID, calls int) []error {
	var wg sync.WaitGroup
	errs := make([]error, calls)
	start := make(chan struct{})
	for i := range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = svc.Invite(ctx, owner, account.InviteInput{Email: fmt.Sprintf("p%d@acme.dev", i)})
		}()
	}
	close(start)
	wg.Wait()
	return errs
}
