package account_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Another context's invite can stop invites to its address, and the list
// it adds to is the one account invites check.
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

// Only the account that has the address confirmed sees the stop and lifts it.
func TestOnlyTheAccountWithTheAddressAllowsInvitesAgain(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@x.dev", account.RoleMember)
	sees := func(id kernel.OwnerID, want string) {
		t.Helper()
		me, err := e.Accounts.Me(ctx, id)
		must(t, err)
		out, err := e.Accounts.StoppedInvites(ctx, me.Email)
		if err != nil || out.Email != want {
			t.Fatalf("%s sees %q %v, want %q", id, out.Email, err, want)
		}
	}
	sees(mai, "")
	must(t, e.Accounts.StopInvitesTo(ctx, "mai@x.dev"))
	must(t, e.Accounts.StopInvitesTo(ctx, "old@x.dev"))
	sees(mai, "mai@x.dev")
	sees(owner, "")
	wantKind(t, e.Accounts.AllowInvites(ctx, owner, "mai@x.dev"), kernel.KindConflict, "somebody else")
	for _, other := range []string{"old@x.dev", "", "not an address"} {
		wantKind(t, e.Accounts.AllowInvites(ctx, mai, other), kernel.KindConflict, "an address they don't have: "+other)
	}
	sees(mai, "mai@x.dev")

	must(t, e.Accounts.AllowInvites(ctx, mai, " MAI@x.dev"))
	must(t, e.Accounts.AllowInvites(ctx, mai, "mai@x.dev"))
	sees(mai, "")
	if stopped, err := e.Accounts.InvitesStopped(ctx, "old@x.dev"); err != nil || !stopped {
		t.Fatalf("the other address: stopped %v %v", stopped, err)
	}
}

// An account without a confirmed address lifts nothing, whatever it names.
func TestAnAccountWithoutAnAddressAllowsNoInvites(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	bo, err := e.Accounts.Create(ctx, account.NewAccount{Name: "Bo", Role: account.RoleMember})
	must(t, err)
	for _, address := range []string{"", "not an address", "mai@x.dev"} {
		wantKind(t, e.Accounts.AllowInvites(ctx, bo.ID, address), kernel.KindConflict, "without an address: "+address)
	}
}
