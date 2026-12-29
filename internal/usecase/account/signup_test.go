package account_test

import (
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// An open sign-up makes a verified member with the server's default limits.
func TestSignUpMakesAMemberWithTheDefaultLimits(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Mailer: e.Mail, Clock: e.Clock,
		Config: account.Config{PublicURL: e.BaseURL, DefaultQuota: account.Quota{MaxArtifacts: 7, MaxBytes: 1 << 20}}})
	must(t, svc.Load(ctx))
	a, err := svc.SignUp(ctx, " New@Example.com ")
	must(t, err)
	if a.Email != "new@example.com" || a.Role != account.RoleMember || a.Suspended() {
		t.Fatalf("account = %+v", a)
	}
	u, err := svc.Usage(ctx, a.ID)
	must(t, err)
	if u.MaxArtifacts != 7 || u.MaxBytes != 1<<20 {
		t.Fatalf("limits = %+v", u)
	}
	got, err := svc.ByEmail(ctx, "new@example.com")
	if err != nil || got.ID != a.ID {
		t.Fatalf("by email = %+v, %v", got, err)
	}
}

// An address that already has an account, or two sign-ups racing for one
// new address, end in the one account; Local mode and bad addresses make none.
func TestSignUpRacesEndInOneAccount(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	mai, _ := e.Member(t, "mai@acme.dev", account.RoleAdmin)
	a, err := e.Accounts.SignUp(ctx, "mai@acme.dev")
	if err != nil || a.ID != mai || a.Role != account.RoleAdmin {
		t.Fatalf("existing = %+v, %v", a, err)
	}
	const n = 8
	ids := make([]kernel.OwnerID, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := e.Accounts.SignUp(ctx, "race@acme.dev")
			if err == nil {
				ids[i] = got.ID
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil || ids[i] != ids[0] {
			t.Fatalf("sign-up %d: %s, %v (first %s)", i, ids[i], errs[i], ids[0])
		}
	}
	if n := e.Accounts.SignedUp(); n != 1 {
		t.Fatalf("%d sign-ups counted for one new account", n)
	}
	list, err := e.Accounts.Accounts(ctx, accessdomain.SingletonOwnerID)
	must(t, err)
	if len(list.Accounts) != 3 {
		t.Fatalf("%d accounts, want owner, mai and race", len(list.Accounts))
	}
	_, err = e.Accounts.SignUp(ctx, "not an address")
	wantKind(t, err, kernel.KindInvalid, "a bad address")

	local := testkit.New(t)
	local.Owner(t)
	_, err = local.Accounts.SignUp(ctx, "new@acme.dev")
	wantKind(t, err, kernel.KindConflict, "sign-up in Local mode")
}
