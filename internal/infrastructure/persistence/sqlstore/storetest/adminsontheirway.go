package storetest

// What an admin does and the end of their role, at the same moment: it is
// stored before the role ends, or refused after.

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

const chief, admin, member = kernel.OwnerID("o_chief"), kernel.OwnerID("o_admin"), kernel.OwnerID("o_member")

// adminStore runs before once ahead of the first transaction, and during once
// when a transaction writes its line of the admin log: its change is made and
// not yet committed.
type adminStore struct {
	account.Store
	before, during func()
}

func runHookOnce(f *func()) {
	if then := *f; then != nil {
		*f = nil
		then()
	}
}

func (a *adminStore) InTx(c context.Context, fn func(account.Repo) error) error {
	runHookOnce(&a.before)
	return a.Store.InTx(c, func(r account.Repo) error { return fn(adminRepo{r, a}) })
}

type adminRepo struct {
	account.Repo
	a *adminStore
}

func (r adminRepo) AddAction(c context.Context, x *account.Action) error {
	runHookOnce(&r.a.during)
	return r.Repo.AddAction(c, x)
}

type signinStore struct {
	access.Store
	before, during func()
}

func (a *signinStore) InTx(c context.Context, fn func(access.Repo) error) error {
	runHookOnce(&a.before)
	return a.Store.InTx(c, func(r access.Repo) error { return fn(signinRepo{r, a}) })
}

type signinRepo struct {
	access.Repo
	a *signinStore
}

func (r signinRepo) SaveSigninSettings(c context.Context, raw []byte, at time.Time) error {
	runHookOnce(&r.a.during)
	return r.Repo.SaveSigninSettings(c, raw, at)
}

type adminWorld struct {
	s      Store
	svc    *account.Service // over held
	held   *adminStore
	signin *signinStore
}

func newAdminWorld(t *testing.T, s Store) *adminWorld {
	t.Helper()
	for id, role := range map[kernel.OwnerID]string{chief: account.RoleOwner, admin: account.RoleAdmin, member: account.RoleMember} {
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: string(id[2:]) + "@example.com", Role: role, CreatedAt: t0}))
	}
	w := &adminWorld{s: s, held: &adminStore{Store: s.Account()}, signin: &signinStore{Store: s.Access()}}
	w.svc = adminService(s, w.held)
	return w
}

func adminService(s Store, over account.Store) *account.Service {
	svc := account.NewService(account.Deps{Store: over, Settings: s.Settings(), Archive: s.Archive(), Clock: kernel.NewFakeClock(t0),
		Bus: eventlog.NewBus(0), Config: account.Config{DefaultMode: account.ModePublic}})
	svc.OnDisable(func(context.Context, kernel.OwnerID) error { return nil })
	return svc
}

// adminActions are what an admin does to others and to the server, each with
// what it needs.
var adminActions = map[string]func(t *testing.T, w *adminWorld) func() error{
	"a role": func(_ *testing.T, w *adminWorld) func() error {
		return func() error { return w.svc.SetRole(ctx, admin, member, account.RoleAdmin) }
	},
	"a suspension": func(_ *testing.T, w *adminWorld) func() error {
		return func() error { return w.svc.Suspend(ctx, admin, member, account.SuspendInput{Suspended: true}) }
	},
	"limits": func(_ *testing.T, w *adminWorld) func() error {
		return func() error { return w.svc.SetQuota(ctx, admin, member, account.QuotaInput{MaxArtifacts: 3}) }
	},
	"a report": func(t *testing.T, w *adminWorld) func() error {
		id := reported(t, w)
		return func() error {
			return w.svc.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: account.ReportSuspended})
		}
	},
	"an invite": func(t *testing.T, w *adminWorld) func() error {
		must(t, w.s.Account().CreateInvite(ctx, &account.Invite{ID: "iv_1", TokenHash: "h", Email: "new@example.com", Role: account.RoleMember,
			InvitedBy: member, CreatedAt: t0, ExpiresAt: t0.Add(account.InviteTTL)}))
		return func() error { return w.svc.RevokeInvite(ctx, admin, "iv_1") }
	},
	"an invite link": func(t *testing.T, w *adminWorld) func() error {
		must(t, w.s.Account().CreateInviteLink(ctx, account.InviteLink{ID: "il_1", InvitedBy: string(member), People: 2, ExpiresAt: kernel.Millis(t0.Add(account.InviteTTL))}, "h", t0))
		return func() error { return w.svc.EndInviteLink(ctx, admin, "il_1") }
	},
	"the mode": func(_ *testing.T, w *adminWorld) func() error {
		return func() error { _, err := w.svc.SetMode(ctx, admin, account.ModePublic); return err }
	},
	"the sign-in settings": func(_ *testing.T, w *adminWorld) func() error {
		svc := access.NewSignin(access.SigninDeps{Store: w.signin, Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0)})
		p := &accessdomain.Principal{Role: accessdomain.RoleAdmin, Owner: admin}
		return func() error { _, err := svc.ChangeSettings(ctx, p, access.SigninSettingsChange{}); return err }
	},
}

func reported(t *testing.T, w *adminWorld) string {
	t.Helper()
	must(t, w.s.Account().CreateAccountReport(ctx, &account.Report{ID: "rp_1", Kind: account.ReportCopy, AccountID: member, Title: "Plan",
		Status: account.ReportOpen, CreatedAt: t0}))
	must(t, w.s.Account().ClaimAccountReport(ctx, "rp_1", admin))
	return "rp_1"
}

// adminEnds are what the owner does to end an admin's role.
var adminEnds = map[string]func(Store) error{
	"demoted": func(s Store) error {
		return adminService(s, s.Account()).SetRole(ctx, chief, admin, account.RoleMember)
	},
	"suspended": func(s Store) error {
		return adminService(s, s.Account()).Suspend(ctx, chief, admin, account.SuspendInput{Suspended: true})
	},
}

// AdminsWhoseRoleEnds checks what an admin was doing when their role ended:
// refused, when the end was first. With during, which starts the end while the
// change is stored but not committed and reports whether it had to wait, the
// change is first and the end comes after it.
func AdminsWhoseRoleEnds(t *testing.T, open func(t *testing.T) Store, during func(t *testing.T, s Store, end func() error) (waited bool, ended func() error)) {
	for how, end := range adminEnds {
		for what, ready := range adminActions {
			t.Run(how+"/"+what+" after", func(t *testing.T) {
				w := newAdminWorld(t, open(t))
				act := ready(t, w)
				stop := func() { must(t, end(w.s)) }
				w.held.before, w.signin.before = stop, stop
				if what == "the sign-in settings" {
					w.held.before = nil
				}
				if err := act(); !kernel.Is(err, kernel.KindForbidden) {
					t.Errorf("a former admin's change: %v; want it refused", err)
				}
			})
			if during == nil {
				continue
			}
			t.Run(how+"/"+what+" before", func(t *testing.T) {
				w := newAdminWorld(t, open(t))
				act := ready(t, w)
				var waited bool
				var ended func() error
				meet := func() { waited, ended = during(t, w.s, func() error { return end(w.s) }) }
				w.held.during, w.signin.during = meet, meet
				must(t, act())
				if ended == nil {
					t.Fatal("the change wrote no line in the log")
				}
				if !waited {
					t.Error("the role ended while the admin's change was still being stored")
				}
				must(t, ended())
			})
		}
	}
}

// DeletionOfAnEndedAdmin checks that an admin's role ends after the deletion
// they make, not in the middle of it. meet starts the end while the deletion is
// under way and says whether the end waited.
func DeletionOfAnEndedAdmin(t *testing.T, s Store, meet func(end func() error, s Store, remove func() error) (waited bool, removed, ended error)) {
	w := newAdminWorld(t, s)
	waited, removed, ended := meet(func() error { return adminEnds["demoted"](s) }, s, func() error {
		return w.svc.DeleteMember(ctx, admin, member, "member@example.com")
	})
	must(t, removed)
	must(t, ended)
	if !waited {
		t.Error("the role ended while the admin's deletion was still being stored")
	}
}
