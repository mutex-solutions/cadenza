package account_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// formerAdmins runs fn once with an admin who became a member, and once with
// one who was suspended, after ready did what they did while still an admin.
func formerAdmins(t *testing.T, ready func(e *testkit.Env, admin kernel.OwnerID) string, fn func(t *testing.T, e *testkit.Env, admin kernel.OwnerID, id string)) {
	t.Helper()
	for name, end := range map[string]func(e *testkit.Env, owner, admin kernel.OwnerID) error{
		"now a member": func(e *testkit.Env, owner, admin kernel.OwnerID) error {
			return e.Accounts.SetRole(ctx, owner, admin, account.RoleMember)
		},
		"suspended": func(e *testkit.Env, owner, admin kernel.OwnerID) error {
			return e.Accounts.Suspend(ctx, owner, admin, account.SuspendInput{Suspended: true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			owner, _ := e.Public(t)
			admin, _ := e.Member(t, "ada@acme.dev", account.RoleAdmin)
			id := ready(e, admin)
			must(t, end(e, owner, admin))
			fn(t, e, admin, id)
		})
	}
}

// An admin reads the admins' lists, and one who no longer is reads none of
// them, also when the request came in while they still were.
func TestAFormerAdminReadsNoList(t *testing.T) {
	lists := func(e *testkit.Env, admin kernel.OwnerID) map[string]error {
		_, accounts := e.Accounts.Accounts(ctx, admin)
		_, log := e.Accounts.AdminLog(ctx, admin)
		_, invites := e.Accounts.Invites(ctx, admin)
		_, reports := e.Accounts.Reports(ctx, admin)
		return map[string]error{"the accounts": accounts, "the log": log, "the invites": invites, "the reports": reports}
	}
	formerAdmins(t, func(e *testkit.Env, admin kernel.OwnerID) string {
		for what, err := range lists(e, admin) {
			if err != nil {
				t.Errorf("an admin reading %s: %v", what, err)
			}
		}
		return ""
	}, func(t *testing.T, e *testkit.Env, admin kernel.OwnerID, _ string) {
		for what, err := range lists(e, admin) {
			wantKind(t, err, kernel.KindForbidden, "reading "+what)
		}
	})
}

// A request can arrive while its sender is still an admin and be read after
// they no longer are: what counts is the account when the change is made.
func TestAFormerAdminClosesNoReport(t *testing.T) {
	formerAdmins(t, func(e *testkit.Env, admin kernel.OwnerID) string {
		about, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
		return openReport(t, e, admin, about, "c_1")
	}, func(t *testing.T, e *testkit.Env, admin kernel.OwnerID, id string) {
		for _, action := range []string{account.ReportDismissed, account.ReportRemoved, account.ReportSuspended} {
			wantKind(t, e.Accounts.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: action}), kernel.KindForbidden, action)
		}
		_, err := e.Accounts.OpenReport(ctx, admin, id)
		wantKind(t, err, kernel.KindForbidden, "opening it")
		if n, err := e.Accounts.CountOpenReports(ctx); err != nil || n != 1 {
			t.Fatalf("%d open reports, %v; want the one", n, err)
		}
	})
}

func TestAFormerAdminInvitesNobody(t *testing.T) {
	formerAdmins(t, func(e *testkit.Env, admin kernel.OwnerID) string {
		out, err := e.Accounts.Invite(ctx, admin, account.InviteInput{Email: "first@acme.dev"})
		must(t, err)
		return out.ID
	}, func(t *testing.T, e *testkit.Env, admin kernel.OwnerID, id string) {
		sent := e.Mail.Count()
		_, err := e.Accounts.Invite(ctx, admin, account.InviteInput{Email: "second@acme.dev"})
		wantKind(t, err, kernel.KindForbidden, "inviting")
		wantKind(t, e.Accounts.RevokeInvite(ctx, admin, id), kernel.KindForbidden, "cancelling an invite")
		list, err := e.Accounts.Invites(ctx, accessdomain.SingletonOwnerID)
		must(t, err)
		if len(list.Invites) != 1 || list.Invites[0].ID != id || e.Mail.Count() != sent {
			t.Fatalf("invites = %+v, %d emails after %d", list.Invites, e.Mail.Count(), sent)
		}
	})
}

func TestAFormerAdminEndsNoInviteLink(t *testing.T) {
	formerAdmins(t, func(e *testkit.Env, admin kernel.OwnerID) string {
		out, err := e.Accounts.NewInviteLink(ctx, admin, e.BaseURL, account.InviteLinkInput{})
		must(t, err)
		return out.ID
	}, func(t *testing.T, e *testkit.Env, admin kernel.OwnerID, id string) {
		wantKind(t, e.Accounts.EndInviteLink(ctx, admin, id), kernel.KindForbidden, "ending a link")
	})
}

func TestAFormerAdminChangesNoServerSetting(t *testing.T) {
	formerAdmins(t, func(*testkit.Env, kernel.OwnerID) string { return "" }, func(t *testing.T, e *testkit.Env, admin kernel.OwnerID, _ string) {
		_, err := e.Accounts.SetMode(ctx, admin, account.ModePublic)
		wantKind(t, err, kernel.KindForbidden, "the mode")
		_, err = start(e, account.UpdateCheckOn, &fakeUpdates{}).SetUpdateCheck(ctx, admin, true)
		wantKind(t, err, kernel.KindForbidden, "the update check")
	})
}
