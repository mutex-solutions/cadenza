package account_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Another context's invite can stop invites to its address, and the list
// it adds to is the one account invites check (R73).
func TestStopInvitesToAnAddress(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	stopped, err := e.Accounts.InvitesStopped(ctx, "Mai@X.dev")
	must(t, err)
	if stopped {
		t.Fatal("stopped before anyone asked")
	}
	must(t, e.Accounts.StopInvitesTo(ctx, "mai@x.dev"))
	must(t, e.Accounts.StopInvitesTo(ctx, "MAI@x.dev"))
	if stopped, err = e.Accounts.InvitesStopped(ctx, "mai@X.DEV"); err != nil || !stopped {
		t.Fatalf("stopped %v %v", stopped, err)
	}
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai@x.dev"})
	wantKind(t, err, kernel.KindForbidden, "an account invite to a stopped address")
}
