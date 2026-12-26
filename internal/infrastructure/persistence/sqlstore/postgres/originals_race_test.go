package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// heldStore runs during inside an invited person's change, after it asked
// again what they may do and before it is stored.
type heldStore struct {
	library.Store
	during func()
}

func (h heldStore) InTx(c context.Context, fn func(library.Repo) error) error {
	return h.Store.InTx(c, func(r library.Repo) error { return fn(heldRepo{r, h.during}) })
}

type heldRepo struct {
	library.Repo
	during func()
}

func (h heldRepo) StarForMember(c context.Context, x library.Reach, at time.Time) error {
	if err := h.Repo.StarForMember(c, x, at); err != nil {
		return err
	}
	h.during()
	return nil
}

// Whatever ends a person's access waits for a change of theirs that is being
// stored, so none is stored after it.
func TestWhatEndsAccessWaitsForAPersonsChange(t *testing.T) {
	const ana, eve = kernel.OwnerID("o_ana"), kernel.OwnerID("o_eve")
	at := time.UnixMilli(1_800_000_000_000)
	ctx := context.Background()
	accounts := func(s *Store) *account.Service {
		svc := account.NewService(account.Deps{Store: s.Account(), Settings: s.Settings(), Archive: s.Archive(), Clock: kernel.NewFakeClock(at)})
		svc.OnDisable(func(context.Context, kernel.OwnerID) error { return nil })
		return svc
	}
	for name, end := range map[string]func(*Store) error{
		"suspending the person": func(s *Store) error {
			return accounts(s).Suspend(ctx, "o_admin", eve, account.SuspendInput{Suspended: true})
		},
		"suspending the owner": func(s *Store) error {
			return accounts(s).Suspend(ctx, "o_admin", ana, account.SuspendInput{Suspended: true})
		},
		"the owner blocks them": func(s *Store) error {
			svc := sharing.NewService(sharing.Deps{Store: s.Sharing(), Accounts: accounts(s), Publisher: eventlog.NewBus(0), Clock: kernel.NewFakeClock(at)})
			return svc.Block(ctx, ana, string(eve), true)
		},
		"deleting the person's account": func(s *Store) error {
			_, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: eve, Email: "eve@example.com", Role: account.RoleMember, Actor: eve,
				Log: account.Action{ID: "al_1", At: at}})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := openEmpty(t) //nolint:contextcheck // the test's own context
			for id, role := range map[kernel.OwnerID]string{"o_admin": account.RoleOwner, ana: account.RoleMember, eve: account.RoleMember} {
				must(t, s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: string(id[2:]) + "@example.com", Role: role, CreatedAt: at}))
			}
			th := library.NewThread(library.Actor{Owner: ana, SessionID: "s_1", MachineID: "m_1"}, "Plan", at)
			must(t, s.Library().CreateThread(ctx, th))
			must(t, s.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: ana, ArtifactID: th.ID, Person: eve, Role: librarydomain.RoleEdit,
				State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: at, AcceptedAt: at}))
			ended := make(chan error, 1)
			early := false
			during := func() {
				go func() { ended <- end(s) }()
				for range 1000 {
					var n int
					must(t, s.p.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n))
					if n > 0 {
						return
					}
					select {
					case err := <-ended:
						early = true
						ended <- err
						return
					case <-time.After(5 * time.Millisecond):
					}
				}
				t.Error("it neither ended nor waited")
			}
			lib := library.NewService(library.Deps{Store: heldStore{s.Library(), during}, Clock: kernel.NewFakeClock(at)})
			x, err := lib.Resolve(ctx, library.Caller{Account: eve}, th.ID, librarydomain.RoleView)
			must(t, err)
			must(t, lib.StarShared(ctx, x, true))
			must(t, <-ended)
			if early {
				t.Error("it was done while the person's change was still being stored: the change is stored after it")
			}
			m, err := s.Library().MemberMarks(ctx, x)
			must(t, err)
			if name == "deleting the person's account" && !m.StarredAt.IsZero() {
				t.Error("the deleted account's mark is still there")
			}
		})
	}
}
