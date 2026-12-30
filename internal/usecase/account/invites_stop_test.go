package account_test

import (
	"context"
	"strings"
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

type inviteLocks struct {
	account.Store
	locked []kernel.OwnerID
}

func (s *inviteLocks) InTx(_ context.Context, fn func(account.Repo) error) error {
	return fn(s)
}

func (s *inviteLocks) LockOwner(_ context.Context, id kernel.OwnerID) error {
	s.locked = append(s.locked, id)
	return nil
}

func TestAllowInvitesDoesNotLockAnAddressTheAccountNoLongerHas(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	store := &inviteLocks{Store: e.Store.Account()}
	s := account.NewService(account.Deps{Store: store})
	wantKind(t, s.AllowInvites(ctx, owner, "old@x.dev"), kernel.KindConflict, "old address")
	if len(store.locked) != 1 || store.locked[0] != owner {
		t.Fatalf("locked %v, want only the account", store.locked)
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

// The invite email promises what a stop does for somebody without an account.
// Only such an address gets one: who has an account can allow invites again.
func TestTheInviteEmailSaysWhatAStopDoes(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	e.Member(t, "mai@x.dev", account.RoleMember)
	_, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "Mai@x.dev"})
	wantKind(t, err, kernel.KindConflict, "an address with an account")
	if len(e.Mail.Sent) != 0 {
		t.Fatalf("an address with an account got %+v", e.Mail.Sent)
	}

	out, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "new@x.dev"})
	must(t, err)
	if !out.Emailed || len(e.Mail.Sent) != 1 || e.Mail.Sent[0].To != "new@x.dev" {
		t.Fatalf("emailed %v: %+v", out.Emailed, e.Mail.Sent)
	}
	const says = "Not interested? Open the link and choose \"Stop all invites to this address\", and nobody on this server can invite you.\n"
	if mail := e.Mail.Sent[0]; !strings.HasSuffix(mail.Text, "\n\n"+says) || mail.HTML != "" {
		t.Errorf("the email says %q %q", mail.Text, mail.HTML)
	}
}
