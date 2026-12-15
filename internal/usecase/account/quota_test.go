package account_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Limits follow the role rules: an admin limits members, only the owner
// limits an admin, and nobody limits the owner or themselves.
func TestQuotaFollowsRoleRules(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	admin, _ := e.Member(t, "admin@acme.dev", account.RoleAdmin)
	other, _ := e.Member(t, "other@acme.dev", account.RoleAdmin)
	mai, _ := e.Member(t, "mai@acme.dev", account.RoleMember)
	tiny := account.QuotaInput{MaxArtifacts: 1, MaxBytes: 1}
	wantKind(t, e.Accounts.SetQuota(ctx, admin, owner, tiny), kernel.KindForbidden, "an admin limiting the owner")
	wantKind(t, e.Accounts.SetQuota(ctx, admin, other, tiny), kernel.KindForbidden, "an admin limiting an admin")
	wantKind(t, e.Accounts.SetQuota(ctx, admin, admin, tiny), kernel.KindForbidden, "an admin limiting themselves")
	must(t, e.Accounts.SetQuota(ctx, admin, mai, tiny))
	must(t, e.Accounts.SetQuota(ctx, owner, other, tiny))
	log, err := e.Accounts.AdminLog(ctx)
	must(t, err)
	quotas := 0
	for _, a := range log.Items {
		if a.Action == "quota" {
			quotas++
		}
	}
	if quotas != 2 {
		t.Fatalf("%d quota changes logged, want 2", quotas)
	}
}
