package account_test

import (
	"context"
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
	log, err := e.Accounts.AdminLog(ctx, account.AdminLogQuery{})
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

// A change of the limits stored after this one counts, whatever order the two
// come back in, and its account has the stored limits until the server's end.
func TestTheLimitsStoredLastCount(t *testing.T) {
	for _, last := range []account.QuotaInput{{MaxArtifacts: 9, MaxBytes: 900}, {}} {
		e := testkit.New(t)
		owner, _ := e.Public(t)
		mai, _ := e.Member(t, "mai@acme.dev", account.RoleMember)
		store := &afterCommit{Store: e.Store.Account()}
		svc := account.NewService(account.Deps{Store: store, Settings: e.Store.Settings(), Clock: e.Clock})
		store.after = func() { must(t, svc.SetQuota(ctx, owner, mai, last)) }
		must(t, svc.SetQuota(ctx, owner, mai, account.QuotaInput{MaxArtifacts: 1, MaxBytes: 1}))
		stored, err := store.AllQuotas(ctx)
		must(t, err)
		got := svc.Limits(mai)
		if want := account.Quota(last); stored[mai] != want || got.MaxArtifacts != want.MaxArtifacts || got.MaxBytes != want.MaxBytes {
			t.Errorf("limits in use %d and %d, stored %+v, want %+v", got.MaxArtifacts, got.MaxBytes, stored[mai], want)
		}
	}
}

// Limits set as an account goes are not kept for it.
func TestLimitsOfADeletedAccountAreNotKept(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@acme.dev", account.RoleMember)
	store := &afterCommit{Store: e.Store.Account()}
	svc := account.NewService(account.Deps{Store: store, Settings: e.Store.Settings(), Clock: e.Clock, Archive: e.Store.Archive()})
	store.after = func() { must(t, svc.DeleteSelf(ctx, mai, "mai@acme.dev")) }
	must(t, svc.SetQuota(ctx, owner, mai, account.QuotaInput{MaxArtifacts: 1, MaxBytes: 1}))
	if got := svc.Limits(mai); got.MaxArtifacts == 1 {
		t.Errorf("the deleted account still has limits: %+v", got)
	}
}

type oneQuota struct {
	account.Store
	t *testing.T
}

func (s oneQuota) AllQuotas(context.Context) (map[kernel.OwnerID]account.Quota, error) {
	s.t.Fatal("changing one account read every quota")
	return nil, nil
}

func TestChangingOneQuotaReadsOnlyThatAccount(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@acme.dev", account.RoleMember)
	svc := account.NewService(account.Deps{Store: oneQuota{e.Store.Account(), t}, Settings: e.Store.Settings(), Clock: e.Clock})
	must(t, svc.SetQuota(ctx, owner, mai, account.QuotaInput{MaxBytes: 42}))
	if got := svc.StorageLimit(mai); got != 42 {
		t.Errorf("limit %d, want 42", got)
	}
}
