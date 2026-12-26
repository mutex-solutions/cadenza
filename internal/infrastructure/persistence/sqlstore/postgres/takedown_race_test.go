package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Of two takedowns of one artifact at the same moment, the second waits for the
// first, and then has nothing left to do.
func TestTwoTakedownsAtOnce(t *testing.T) {
	const ana = kernel.OwnerID("o_ana")
	at, ctx := time.UnixMilli(1_800_000_000_000), context.Background()
	s := openEmpty(t)
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: ana, Email: "ana@example.com", Role: account.RoleMember, CreatedAt: at}))
	th := library.NewThread(library.Actor{Owner: ana, SessionID: "s_1", MachineID: "m_1"}, "Plan", at)
	must(t, s.Library().CreateThread(ctx, th))
	type answer struct {
		first bool
		err   error
	}
	second := make(chan answer, 1)
	must(t, s.Account().InTx(ctx, func(r account.Repo) error {
		if first, err := r.TakeDownArtifact(ctx, ana, th.ID, at); err != nil || !first {
			t.Errorf("the first: %v %v", first, err)
		}
		go func() {
			first, err := s.Sharing().TakeDownArtifact(ctx, ana, th.ID, at)
			second <- answer{first, err}
		}()
		for range 1000 {
			var n int
			must(t, s.p.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n))
			if n > 0 {
				return nil
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Error("the second did not wait")
		return nil
	}))
	if got := <-second; got.err != nil || got.first {
		t.Errorf("the second: %v %v, want nothing changed and no error", got.first, got.err)
	}
}
