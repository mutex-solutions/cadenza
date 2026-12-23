package postgres

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// hookStore wraps the account store so a test can observe every transaction
// as it reaches the per-account lock.
type hookStore struct {
	account.Store
	lockEntered chan struct{}
}

func (h *hookStore) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return h.Store.InTx(ctx, func(r account.Repo) error {
		return fn(&hookRepo{Repo: r, lockEntered: h.lockEntered})
	})
}

type hookRepo struct {
	account.Repo
	lockEntered chan struct{}
}

func (r *hookRepo) LockOwner(ctx context.Context, owner kernel.OwnerID) error {
	if r.lockEntered != nil {
		r.lockEntered <- struct{}{}
	}
	return r.Repo.LockOwner(ctx, owner)
}

// quietMailer is on and sends nothing: invites need email.
type quietMailer struct{}

func (quietMailer) Enabled() bool                            { return true }
func (quietMailer) Send(context.Context, account.Mail) error { return nil }

// Concurrent invites from one account must not all pass the daily limit: every
// invocation takes the account lock before counting, and the lock is held until
// the transaction commits.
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
	svc := account.NewService(account.Deps{Store: hs, Settings: st.Settings(), Mailer: quietMailer{}, Clock: kernel.NewFakeClock(time.Now()),
		Config: account.Config{ModeEnv: account.ModePublic, PublicURL: "https://cadenza.test", InvitesPerDay: 1}})
	svc.UseInviteSignIn(func(context.Context) (bool, error) { return true, nil })
	if err := svc.Load(ctx); err != nil {
		t.Fatal(err)
	}
	owner, err := svc.Create(ctx, account.NewAccount{Email: "owner@acme.dev"})
	if err != nil {
		t.Fatal(err)
	}

	const calls = 12
	hs.lockEntered = make(chan struct{}, calls)
	releaseLock, txDone := holdOwnerLock(t, st, owner.ID)
	errs := runInvites(ctx, svc, owner, calls)
	waitForLock(t, calls, hs.lockEntered, errs)
	releaseLock()
	if err := <-txDone; err != nil {
		t.Fatal(err)
	}
	if ok := checkInviteResults(t, errs, calls); ok != 1 {
		t.Fatalf("%d invites passed a limit of 1", ok)
	}
	if n, err := st.Account().CountInvitesSince(ctx, owner.ID, time.Now().Add(-24*time.Hour)); err != nil || n != 1 {
		t.Fatalf("stored invites = %d, %v", n, err)
	}
}

// holdOwnerLock runs a transaction holding owner's account lock until the
// returned release is called.
func holdOwnerLock(t *testing.T, st *Store, owner kernel.OwnerID) (func(), <-chan error) {
	t.Helper()
	ctx := context.Background()
	held, release := make(chan error, 1), make(chan struct{})
	var once sync.Once
	unlock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unlock)
	txDone := make(chan error, 1)
	go func() {
		txDone <- st.Account().InTx(ctx, func(r account.Repo) error {
			if err := r.LockOwner(ctx, owner); err != nil {
				held <- err
				return err
			}
			held <- nil
			<-release
			return nil
		})
	}()
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	return unlock, txDone
}

func runInvites(ctx context.Context, svc *account.Service, owner *account.Account, calls int) <-chan error {
	errs := make(chan error, calls)
	start := make(chan struct{})
	for i := range calls {
		go func() {
			<-start
			_, err := svc.Invite(ctx, owner.ID, account.InviteInput{Email: fmt.Sprintf("p%d@acme.dev", i)})
			errs <- err
		}()
	}
	close(start)
	return errs
}

// waitForLock waits until every invitation has reached the account lock
// before the holding transaction is released.
func waitForLock(t *testing.T, calls int, entered <-chan struct{}, errs <-chan error) {
	t.Helper()
	for i := 0; i < calls; i++ {
		select {
		case <-entered:
		case err := <-errs:
			t.Fatalf("Invite returned before taking the account lock: %v", err)
		}
	}
}

func checkInviteResults(t *testing.T, errs <-chan error, calls int) int {
	t.Helper()
	ok := 0
	for range calls {
		err := <-errs
		if err == nil {
			ok++
		} else if !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	return ok
}
