package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// An approval that arrives before its account is deleted, and is read after,
// pairs nothing: a machine would outlive the account, whose suspension is
// only in this process's memory.
func TestADeletedOrSuspendedAccountPairsNoMachine(t *testing.T) {
	for name, end := range map[string]func(e *testkit.Env, owner, mai kernel.OwnerID) error{
		"deleted": func(e *testkit.Env, _, mai kernel.OwnerID) error {
			return e.Accounts.DeleteSelf(ctx, mai, "mai@acme.dev")
		},
		"suspended": func(e *testkit.Env, owner, mai kernel.OwnerID) error {
			return e.Accounts.Suspend(ctx, owner, mai, account.SuspendInput{Suspended: true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			owner, _ := e.Public(t)
			mai, _ := e.Member(t, "mai@acme.dev", account.RoleMember)
			start, err := e.Access.PairStart(ctx, "laptop", access.PairOrigin{})
			must(t, err)
			must(t, end(e, owner, mai))
			if _, err := e.Access.PairApprove(ctx, mai, start.Code, ""); err == nil {
				t.Fatal("the account paired a machine")
			}
			if ms, err := e.Access.Machines(ctx, person(mai)); err != nil || len(ms.Machines) != 0 {
				t.Fatalf("machines = %+v, %v", ms, err)
			}
			if poll, err := e.Access.PairPoll(ctx, start.PairID, start.Secret); err != nil || poll.Status != access.PairPending {
				t.Fatalf("the pairing is %+v, %v; want it still waiting", poll, err)
			}
		})
	}
}
