package account_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Reports go to the admins with a verified address: never members, never a
// suspended admin, never an owner with no email (password setup).
func TestAdminEmails(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	e.Member(t, "ana@acme.dev", account.RoleAdmin)
	e.Member(t, "mai@acme.dev", account.RoleMember)
	alex, _ := e.Member(t, "alex@acme.dev", account.RoleAdmin)
	must(t, e.Accounts.Suspend(ctx, owner, alex, account.SuspendInput{Suspended: true}))
	got, err := e.Accounts.AdminEmails(ctx)
	must(t, err)
	if !slices.Equal(got, []string{"ana@acme.dev"}) {
		t.Fatalf("admin emails = %v", got)
	}
}
