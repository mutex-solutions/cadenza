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

// writtenStore runs during inside an invited person's change, once its
// version is stored and before it commits.
type writtenStore struct {
	library.Store
	during func()
}

func (h writtenStore) InTx(c context.Context, fn func(library.Repo) error) error {
	return h.Store.InTx(c, func(r library.Repo) error { return fn(writtenRepo{r, h.during}) })
}

type writtenRepo struct {
	library.Repo
	during func()
}

func (h writtenRepo) CreatePost(c context.Context, p *library.Post) error {
	if err := h.Repo.CreatePost(c, p); err != nil {
		return err
	}
	h.during()
	return nil
}

// What ends the person's own account waits for what they are writing in
// somebody else's artifact, so nothing of theirs is stored after it.
func TestWhatEndsAnAccountWaitsForWhatItWrites(t *testing.T) {
	const ana, eve = kernel.OwnerID("o_ana"), kernel.OwnerID("o_eve")
	at := time.UnixMilli(1_800_000_000_000)
	ctx := context.Background()
	for name, end := range map[string]func(*Store) error{
		"suspending": func(s *Store) error {
			svc := account.NewService(account.Deps{Store: s.Account(), Settings: s.Settings(), Archive: s.Archive(), Clock: kernel.NewFakeClock(at)})
			svc.OnDisable(func(context.Context, kernel.OwnerID) error { return nil })
			return svc.Suspend(ctx, "o_admin", eve, account.SuspendInput{Suspended: true})
		},
		"deleting": func(s *Store) error {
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
			for range 2 {
				_, err := th.AddPost(at)
				must(t, err)
			}
			must(t, s.Library().CreateThread(ctx, th))
			for seq, id := range []string{"p_one", "p_two"} {
				must(t, s.Library().CreatePost(ctx, &library.Post{ID: id, Owner: ana, ThreadID: th.ID, Seq: seq + 1, Title: "Plan", RetryID: id, CreatedAt: at}))
			}
			must(t, s.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: ana, ArtifactID: th.ID, Person: eve, Role: librarydomain.RoleEdit,
				State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: at, AcceptedAt: at}))
			ended, early := make(chan error, 1), false
			during := func() {
				go func() { ended <- end(s) }()
				early = endedOrWaits(ctx, t, s, ended)
			}
			lib := library.NewService(library.Deps{Store: writtenStore{s.Library(), during}, Files: storedFiles{}, Clock: kernel.NewFakeClock(at), Publisher: eventlog.NewBus(0)})
			x, err := lib.Resolve(ctx, library.Caller{Account: eve}, th.ID, librarydomain.RoleEdit)
			must(t, err)
			_, err = lib.PutBackAs(ctx, x, library.PutBackInput{Version: 1, BaseVersion: 2})
			must(t, err)
			must(t, <-ended)
			if early {
				t.Error("it was done while the person's version was still being stored")
			}
		})
	}
}

// endedOrWaits reports whether what sends to ended is done, or false once it
// waits for a lock.
func endedOrWaits(ctx context.Context, t *testing.T, s *Store, ended chan error) bool {
	t.Helper()
	for range 1000 {
		var n int
		must(t, s.p.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n))
		if n > 0 {
			return false
		}
		select {
		case err := <-ended:
			ended <- err
			return true
		case <-time.After(5 * time.Millisecond):
		}
	}
	t.Error("it neither ended nor waited")
	return false
}
