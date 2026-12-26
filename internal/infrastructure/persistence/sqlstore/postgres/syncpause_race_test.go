package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A page recorded while somebody is being let in waits for that, and then sees
// that they can edit: none is made between the pause and the person.
func TestAPageWaitsForSomebodyBeingLetIn(t *testing.T) {
	const ana, eve = kernel.OwnerID("o_ana"), kernel.OwnerID("o_eve")
	at := time.UnixMilli(1_800_000_000_000)
	ctx := context.Background()
	s := openEmpty(t)
	for _, id := range []kernel.OwnerID{ana, eve} {
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: string(id[2:]) + "@example.com", Role: account.RoleMember, CreatedAt: at}))
	}
	th := library.NewThread(library.Actor{Owner: ana, SessionID: "s_1", MachineID: "m_1"}, "Plan", at)
	must(t, s.Library().CreateThread(ctx, th))
	type answer struct {
		others bool
		err    error
	}
	seen := make(chan answer, 1)
	must(t, s.Sharing().InTx(ctx, func(r sharing.Repo) error {
		if err := r.HoldArtifact(ctx, ana, th.ID); err != nil {
			return err
		}
		if err := r.SaveSharePerson(ctx, sharing.SharePerson{Owner: ana, ArtifactID: th.ID, Person: eve, Role: librarydomain.RoleEdit,
			State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: at, AcceptedAt: at}); err != nil {
			return err
		}
		go func() {
			var a answer
			a.err = s.Sharing().InTx(ctx, func(r sharing.Repo) error {
				if err := r.HoldArtifact(ctx, ana, th.ID); err != nil {
					return err
				}
				var err error
				a.others, err = r.OthersCanEdit(ctx, ana, th.ID, at)
				return err
			})
			seen <- a
		}()
		for range 1000 {
			var n int
			if err := s.p.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return nil
			}
			select {
			case a := <-seen:
				seen <- a
				t.Error("it did not wait")
				return nil
			case <-time.After(5 * time.Millisecond):
			}
		}
		t.Error("it neither ended nor waited")
		return nil
	}))
	if a := <-seen; a.err != nil || !a.others {
		t.Errorf("after the wait: others can edit %v (%v)", a.others, a.err)
	}
}
