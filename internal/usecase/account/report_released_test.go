package account_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Reports an admin opened are free again once they are no active admin: the
// others open and close them. One they closed stays theirs.
func TestReportsOfAFormerAdminAreFree(t *testing.T) {
	closed := ""
	formerAdmins(t, func(e *testkit.Env, admin kernel.OwnerID) string {
		about, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
		closed = openReport(t, e, admin, about, "c_2")
		must(t, e.Accounts.ResolveReport(ctx, admin, closed, account.ReportResolveInput{Action: account.ReportDismissed}))
		return openReport(t, e, admin, about, "c_1")
	}, func(t *testing.T, e *testkit.Env, admin kernel.OwnerID, id string) {
		all, err := e.Store.Account().ListAccounts(ctx)
		must(t, err)
		owner := all[slices.IndexFunc(all, func(a account.Account) bool { return a.Role == account.RoleOwner })]
		wantHandler(t, e, id, "")
		wantHandler(t, e, closed, admin)
		_, err = e.Accounts.OpenReport(ctx, owner.ID, id)
		must(t, err)
		wantHandler(t, e, id, owner.ID)
		must(t, e.Accounts.ResolveReport(ctx, owner.ID, id, account.ReportResolveInput{Action: account.ReportDismissed}))
	})
}

// A new role that is still admin, and enabling an account, take nothing away.
func TestAnAdminWhoStaysOneKeepsTheirReports(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	admin, _ := e.Member(t, "ada@acme.dev", account.RoleAdmin)
	about, _ := e.Member(t, "alex@acme.dev", account.RoleMember)
	id := openReport(t, e, admin, about, "c_1")
	must(t, e.Accounts.SetRole(ctx, owner, admin, account.RoleAdmin))
	must(t, e.Accounts.Suspend(ctx, owner, admin, account.SuspendInput{}))
	wantHandler(t, e, id, admin)
	_, err := e.Accounts.OpenReport(ctx, owner, id)
	wantKind(t, err, kernel.KindForbidden, "a report another admin handles")
}

func wantHandler(t *testing.T, e *testkit.Env, id string, want kernel.OwnerID) {
	t.Helper()
	rep, err := e.Store.Account().GetAccountReport(ctx, id)
	must(t, err)
	if rep.HandledBy != want {
		t.Fatalf("report %s is handled by %q, want %q", id, rep.HandledBy, want)
	}
}
