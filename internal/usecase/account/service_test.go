package account_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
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
	if e.Accounts.Mode() != account.ModeLocal || e.Accounts.ServerMode().Locked {
		t.Fatalf("fresh server: %+v", e.Accounts.ServerMode())
	}
	me, err := e.Accounts.Me(ctx, owner)
	must(t, err)
	if me.Role != account.RoleOwner || me.Mode != account.ModeLocal {
		t.Fatalf("me = %+v: the first account is the owner", me)
	}
	out, err := e.Accounts.SetMode(ctx, owner, account.ModePublic)
	must(t, err)
	if out.Mode != account.ModePublic || !e.Accounts.Public() || !out.Email {
		t.Fatalf("after switching: %+v", out)
	}
	_, err = e.Accounts.SetMode(ctx, owner, "hosted")
	wantKind(t, err, kernel.KindInvalid, "an unknown mode")
	log, err := e.Accounts.AdminLog(ctx, account.AdminLogQuery{})
	must(t, err)
	if len(log.Items) != 1 || log.Items[0].Action != "mode" || log.Items[0].Detail != account.ModePublic {
		t.Fatalf("log = %+v", log.Items)
	}
	// The setting survives a restart.
	again := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock})
	must(t, again.Load(ctx))
	if again.Mode() != account.ModePublic {
		t.Fatal("the mode must be kept")
	}
}

// The question before the switch to Public says who can then join.
func TestLocalModeTellsThatPublicHasOpenSignup(t *testing.T) {
	svc := account.NewService(account.Deps{Config: account.Config{DefaultMode: account.ModeLocal, OpenSignup: true}})
	if !svc.ServerMode().OpenSignup {
		t.Fatalf("%+v", svc.ServerMode())
	}
}

// CADENZA_MODE wins and the setting can't change it.
func TestModeLockedByEnvironment(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock,
		Config: account.Config{ModeEnv: account.ModePublic}})
	must(t, svc.Load(ctx))
	if svc.ServerMode().OpenSignup {
		t.Fatal("sign-up is by invite unless CADENZA_SIGNUP opens it")
	}
	if svc.Mode() != account.ModePublic || !svc.ServerMode().Locked {
		t.Fatalf("locked: %+v", svc.ServerMode())
	}
	_, err := svc.SetMode(ctx, owner, account.ModeLocal)
	wantKind(t, err, kernel.KindConflict, "changing a locked mode")
}

// Mode precedence: CADENZA_MODE (locked) over a stored setting over the
// startup default resolved from the addresses.
func TestModePrecedence(t *testing.T) {
	t.Run("startup default", func(t *testing.T) {
		e := testkit.New(t)
		svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock,
			Config: account.Config{DefaultMode: account.ModePublic}})
		must(t, svc.Load(ctx))
		if svc.Mode() != account.ModePublic || !svc.Public() || svc.ServerMode().Locked {
			t.Fatalf("startup default: %+v", svc.ServerMode())
		}
	})
	t.Run("stored setting overrides the default", func(t *testing.T) {
		e := testkit.New(t)
		must(t, e.Store.Settings().SetSetting(ctx, "server_mode", account.ModeLocal))
		svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock,
			Config: account.Config{DefaultMode: account.ModePublic}})
		must(t, svc.Load(ctx))
		if svc.Mode() != account.ModeLocal || svc.ServerMode().Locked {
			t.Fatalf("stored mode: %+v", svc.ServerMode())
		}
	})
	t.Run("environment overrides stored and locks", func(t *testing.T) {
		e := testkit.New(t)
		must(t, e.Store.Settings().SetSetting(ctx, "server_mode", account.ModeLocal))
		owner, _ := e.Owner(t)
		svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock,
			Config: account.Config{ModeEnv: account.ModePublic, DefaultMode: account.ModeLocal}})
		must(t, svc.Load(ctx))
		if svc.Mode() != account.ModePublic || !svc.ServerMode().Locked {
			t.Fatalf("locked mode: %+v", svc.ServerMode())
		}
		_, err := svc.SetMode(ctx, owner, account.ModeLocal)
		wantKind(t, err, kernel.KindConflict, "changing a locked mode")
	})
}

// Switching to Local refuses a server with a public address, like startup
// with CADENZA_MODE=local does.
func TestSetModeRefusesLocalWithPublicAddress(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock,
		Config: account.Config{DefaultMode: account.ModePublic, PublicAddress: "CADENZA_PUBLIC_URL https://cadenza.example.com"}})
	must(t, svc.Load(ctx))
	_, err := svc.SetMode(ctx, owner, account.ModeLocal)
	if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "public address") {
		t.Fatalf("Local with a public address: %v", err)
	}
	if svc.Mode() != account.ModePublic {
		t.Fatalf("mode changed to %q", svc.Mode())
	}
}

// Local is one person's space: no second account, no invites, and a
// server with others can't go back to Local.
func TestLocalIsOnePersonsSpace(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, err := e.Accounts.Create(ctx, account.NewAccount{Email: "mai@acme.dev"})
	wantKind(t, err, kernel.KindConflict, "a second account in Local mode")
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev"})
	wantKind(t, err, kernel.KindConflict, "an invite in Local mode")
	wantKind(t, e.Accounts.CheckJoin(ctx, "unused", "Mai"), kernel.KindConflict, "checking a link in Local mode")
	e.Public(t)
	e.Member(t, "mai@acme.dev", account.RoleMember)
	_, err = e.Accounts.SetMode(ctx, owner, account.ModeLocal)
	wantKind(t, err, kernel.KindConflict, "Local with two accounts")
}

// Admins change members; only the owner changes admins; nobody changes the
// owner or themselves.
func TestRoles(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@acme.dev", account.RoleMember)
	alex, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
	if r, err := e.Accounts.Me(ctx, mai); err != nil || r.Role != account.RoleMember {
		t.Fatalf("a new member's role: %q %v", r.Role, err)
	}
	must(t, e.Accounts.SetRole(ctx, owner, mai, account.RoleAdmin))
	if r, err := e.Accounts.Me(ctx, mai); err != nil || r.Role != account.RoleAdmin {
		t.Fatalf("an admin's role: %q %v", r.Role, err)
	}
	must(t, e.Accounts.SetRole(ctx, mai, alex, account.RoleAdmin))
	wantKind(t, e.Accounts.SetRole(ctx, mai, alex, account.RoleMember), kernel.KindForbidden, "an admin demoting an admin")
	wantKind(t, e.Accounts.SetRole(ctx, mai, owner, account.RoleMember), kernel.KindForbidden, "changing the owner")
	wantKind(t, e.Accounts.SetRole(ctx, mai, mai, account.RoleMember), kernel.KindForbidden, "changing yourself")
	wantKind(t, e.Accounts.SetRole(ctx, owner, alex, account.RoleOwner), kernel.KindInvalid, "giving the owner role")
	list, err := e.Accounts.Accounts(ctx)
	must(t, err)
	roles := map[string]string{}
	for _, a := range list.Accounts {
		roles[a.ID] = a.Role
	}
	if len(list.Accounts) != 3 || roles[string(alex)] != account.RoleAdmin || roles[string(owner)] != account.RoleOwner {
		t.Fatalf("accounts = %+v", list.Accounts)
	}
}

// A suspended account's web sessions, machine keys and session keys all stop
// at once, and come back when the suspension is lifted.
func TestSuspendStopsEveryCredential(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, web := e.Member(t, "mai@acme.dev", account.RoleMember)
	machineKey := pairAs(t, e, mai, "mai-laptop")
	sessionKey, _ := e.Session(t, machineKey, "s1")
	must(t, e.Accounts.Suspend(ctx, owner, mai, account.SuspendInput{Suspended: true, Reason: "spam"}))
	for name, key := range map[string]string{"web": web, "machine": machineKey, "session": sessionKey} {
		_, err := e.Access.Authenticate(ctx, key)
		wantKind(t, err, kernel.KindForbidden, name+" key of a suspended account")
	}
	_, err := e.SignIn(mai)
	wantKind(t, err, kernel.KindForbidden, "signing in while suspended")
	wantKind(t, e.Accounts.CheckSignIn(ctx, mai), kernel.KindForbidden, "sign-in check")
	wantKind(t, e.Accounts.Suspend(ctx, mai, owner, account.SuspendInput{Suspended: true}), kernel.KindForbidden, "suspending the owner")
	must(t, e.Accounts.Suspend(ctx, owner, mai, account.SuspendInput{}))
	if _, err := e.Access.Authenticate(ctx, sessionKey); err != nil {
		t.Fatalf("after lifting: %v", err)
	}
}

// pairAs pairs a machine for account id, as its person typing the code would.
func pairAs(t *testing.T, e *testkit.Env, id kernel.OwnerID, name string) string {
	t.Helper()
	start, err := e.Access.PairStart(ctx, name, access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	must(t, err)
	_, err = e.Access.PairApprove(ctx, id, start.Code, name)
	must(t, err)
	poll, err := e.Access.PairPoll(ctx, start.PairID, start.Secret)
	must(t, err)
	return poll.MachineKey
}

// An account's name is cut after 80 characters, not 80 bytes.
func TestAnAccountsNameIsCutByCharacters(t *testing.T) {
	e := testkit.New(t)
	e.Owner(t)
	e.Public(t)
	name := strings.Repeat("ế", 80)
	a, err := e.Accounts.Create(ctx, account.NewAccount{Email: "mai@acme.dev", Name: name + "ế"})
	must(t, err)
	if a.Name != name {
		t.Fatalf("the name is %q", a.Name)
	}
}
