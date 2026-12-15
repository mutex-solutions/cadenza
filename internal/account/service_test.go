package account_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/account"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

var ctx = context.Background()

func wantKind(t *testing.T, err error, k kernel.Kind, what string) {
	t.Helper()
	if !kernel.Is(err, k) {
		t.Fatalf("%s: %v, want %s", what, err, k)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A fresh server is Local; the setting switches it, and a log says who did.
func TestModeSwitches(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	if e.Accounts.Mode() != spec.ModeLocal || e.Accounts.ServerMode().Locked {
		t.Fatalf("fresh server: %+v", e.Accounts.ServerMode())
	}
	me, err := e.Accounts.Me(ctx, owner)
	must(t, err)
	if me.Role != spec.RoleOwner || me.Mode != spec.ModeLocal {
		t.Fatalf("me = %+v: the first account is the owner", me)
	}
	out, err := e.Accounts.SetMode(ctx, owner, spec.ModePublic)
	must(t, err)
	if out.Mode != spec.ModePublic || !e.Accounts.Public() || !out.Email {
		t.Fatalf("after switching: %+v", out)
	}
	_, err = e.Accounts.SetMode(ctx, owner, "hosted")
	wantKind(t, err, kernel.KindInvalid, "an unknown mode")
	log, err := e.Accounts.AdminLog(ctx)
	must(t, err)
	if len(log.Items) != 1 || log.Items[0].Action != "mode" || log.Items[0].Detail != spec.ModePublic {
		t.Fatalf("log = %+v", log.Items)
	}
	// The setting survives a restart.
	again := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock})
	must(t, again.Load(ctx))
	if again.Mode() != spec.ModePublic {
		t.Fatal("the mode must be kept")
	}
}

// CADENZA_MODE wins and the setting can't change it (R35).
func TestModeLockedByEnvironment(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock,
		Config: account.Config{ModeEnv: spec.ModePublic}})
	must(t, svc.Load(ctx))
	if svc.Mode() != spec.ModePublic || !svc.ServerMode().Locked {
		t.Fatalf("locked: %+v", svc.ServerMode())
	}
	_, err := svc.SetMode(ctx, owner, spec.ModeLocal)
	wantKind(t, err, kernel.KindConflict, "changing a locked mode")
}

// Local is one person's space (R68): no second account, no invites, and a
// server with others can't go back to Local.
func TestLocalIsOnePersonsSpace(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, err := e.Accounts.Create(ctx, account.NewAccount{Email: "mai@acme.dev"})
	wantKind(t, err, kernel.KindConflict, "a second account in Local mode")
	_, err = e.Accounts.Invite(ctx, owner, spec.InviteInput{Email: "mai@acme.dev"})
	wantKind(t, err, kernel.KindConflict, "an invite in Local mode")
	e.Public(t)
	e.Member(t, "mai@acme.dev", spec.RoleMember)
	_, err = e.Accounts.SetMode(ctx, owner, spec.ModeLocal)
	wantKind(t, err, kernel.KindConflict, "Local with two accounts")
}

// Admins change members; only the owner changes admins; nobody changes the
// owner or themselves.
func TestRoles(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@acme.dev", spec.RoleMember)
	alex, _ := e.Member(t, "alex@acme.dev", spec.RoleMember)
	_, err := e.Accounts.RequireAdmin(ctx, mai)
	wantKind(t, err, kernel.KindForbidden, "a member running the server")
	must(t, e.Accounts.SetRole(ctx, owner, mai, spec.RoleAdmin))
	if _, err := e.Accounts.RequireAdmin(ctx, mai); err != nil {
		t.Fatalf("an admin: %v", err)
	}
	must(t, e.Accounts.SetRole(ctx, mai, alex, spec.RoleAdmin))
	wantKind(t, e.Accounts.SetRole(ctx, mai, alex, spec.RoleMember), kernel.KindForbidden, "an admin demoting an admin")
	wantKind(t, e.Accounts.SetRole(ctx, mai, owner, spec.RoleMember), kernel.KindForbidden, "changing the owner")
	wantKind(t, e.Accounts.SetRole(ctx, mai, mai, spec.RoleMember), kernel.KindForbidden, "changing yourself")
	wantKind(t, e.Accounts.SetRole(ctx, owner, alex, spec.RoleOwner), kernel.KindInvalid, "giving the owner role")
	list, err := e.Accounts.Accounts(ctx)
	must(t, err)
	roles := map[string]string{}
	for _, a := range list.Accounts {
		roles[a.ID] = a.Role
	}
	if len(list.Accounts) != 3 || roles[string(alex)] != spec.RoleAdmin || roles[string(owner)] != spec.RoleOwner {
		t.Fatalf("accounts = %+v", list.Accounts)
	}
}

// A suspended account's web sessions, machine keys and session keys all stop
// at once, and come back when the suspension is lifted.
func TestSuspendStopsEveryCredential(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, web := e.Member(t, "mai@acme.dev", spec.RoleMember)
	machineKey := pairAs(t, e, mai, "mai-laptop")
	sessionKey, _ := e.Session(t, machineKey, "s1")
	must(t, e.Accounts.Suspend(ctx, owner, mai, spec.AccountSuspendInput{Suspended: true, Reason: "spam"}))
	for name, key := range map[string]string{"web": web, "machine": machineKey, "session": sessionKey} {
		_, err := e.Access.Authenticate(ctx, key)
		wantKind(t, err, kernel.KindForbidden, name+" key of a suspended account")
	}
	_, _, err := e.Access.StartWebSession(ctx, mai)
	wantKind(t, err, kernel.KindForbidden, "signing in while suspended")
	wantKind(t, e.Accounts.CheckSignIn(ctx, mai), kernel.KindForbidden, "sign-in check")
	wantKind(t, e.Accounts.Suspend(ctx, mai, owner, spec.AccountSuspendInput{Suspended: true}), kernel.KindForbidden, "suspending the owner")
	must(t, e.Accounts.Suspend(ctx, owner, mai, spec.AccountSuspendInput{}))
	if _, err := e.Access.Authenticate(ctx, sessionKey); err != nil {
		t.Fatalf("after lifting: %v", err)
	}
}

// pairAs pairs a machine for account id, as its person typing the code would.
func pairAs(t *testing.T, e *testkit.Env, id kernel.OwnerID, name string) string {
	t.Helper()
	start, err := e.Access.PairStart(ctx, name)
	must(t, err)
	_, err = e.Access.PairApprove(ctx, id, start.Code, name)
	must(t, err)
	poll, err := e.Access.PairPoll(ctx, start.PairID, start.Secret)
	must(t, err)
	return poll.MachineKey
}
