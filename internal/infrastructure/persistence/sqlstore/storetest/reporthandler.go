package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// An open report is the active admin's who opened it. One whose handler is
// suspended, a member or gone is free for the next admin. Only its handler
// closes it.
func testReportHandler(t *testing.T, s Store) {
	r := s.Account()
	for id, role := range map[kernel.OwnerID]string{"o_1": account.RoleOwner, "o_active": account.RoleAdmin, "o_out": account.RoleAdmin, "o_member": account.RoleMember} {
		must(t, r.CreateAccount(ctx, &account.Account{ID: id, Email: string(id) + "@acme.dev", Role: role, CreatedAt: t0}))
	}
	_, err := r.SetSuspended(ctx, "o_out", &t0)
	must(t, err)
	handler := func(id string, want kernel.OwnerID) {
		t.Helper()
		if got, err := r.GetAccountReport(ctx, id); err != nil || got.HandledBy != want {
			t.Errorf("%s is handled by %q, %v; want %q", id, got.HandledBy, err, want)
		}
	}
	for by, want := range map[kernel.OwnerID]kernel.OwnerID{"o_active": "o_active", "o_out": "o_1", "o_member": "o_1", "o_gone": "o_1"} {
		id := "rp_" + string(by)
		must(t, r.CreateAccountReport(ctx, &account.Report{ID: id, Kind: account.ReportCopy, AccountID: "o_about", CreatedAt: t0}))
		must(t, r.ClaimAccountReport(ctx, id, by))
		handler(id, by)
		must(t, r.ClaimAccountReport(ctx, id, "o_1"))
		handler(id, want)
	}
	for _, id := range []string{"rp_open", "rp_closed"} {
		must(t, r.CreateAccountReport(ctx, &account.Report{ID: id, Kind: account.ReportCopy, AccountID: "o_about", CreatedAt: t0}))
		must(t, r.ClaimAccountReport(ctx, id, "o_active"))
	}
	closed := func(id string, by kernel.OwnerID, want bool) {
		t.Helper()
		if ok, err := r.CloseAccountReport(ctx, id, by, account.ReportDismissed, "", t0); err != nil || ok != want {
			t.Errorf("%s closed by %q: %v, %v; want %v", id, by, ok, err, want)
		}
	}
	closed("rp_closed", "o_1", false)
	closed("rp_closed", "", false)
	closed("rp_closed", "o_active", true)
	must(t, r.ReleaseAccountReports(ctx, "o_active"))
	closed("rp_open", "o_active", false)
	handler("rp_open", "")
	handler("rp_closed", "o_active")
	handler("rp_o_out", "o_1")
}
