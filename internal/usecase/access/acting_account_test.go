package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// A request can arrive while its sender is still an admin and be read after
// they no longer are: what counts is the account when the settings change.
func TestAFormerAdminChangesNoSigninSettings(t *testing.T) {
	for name, end := range map[string]func(e *testkit.Env, owner, admin kernel.OwnerID) error{
		"now a member": func(e *testkit.Env, owner, admin kernel.OwnerID) error {
			return e.Accounts.SetRole(ctx, owner, admin, account.RoleMember)
		},
		"suspended": func(e *testkit.Env, owner, admin kernel.OwnerID) error {
			return e.Accounts.Suspend(ctx, owner, admin, account.SuspendInput{Suspended: true})
		},
		"deleted": func(e *testkit.Env, owner, admin kernel.OwnerID) error {
			return e.Accounts.DeleteMember(ctx, owner, admin, "ada@acme.dev")
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			owner, _ := e.Public(t)
			admin, tok := e.Member(t, "ada@acme.dev", account.RoleAdmin)
			p, err := e.Access.Authenticate(ctx, tok)
			must(t, err)
			before, err := e.Signin.Settings(ctx)
			must(t, err)
			must(t, end(e, owner, admin))
			on := !before.Password
			_, err = e.Signin.ChangeSettings(ctx, p, access.SigninSettingsChange{Password: &on})
			wantKind(t, err, kernel.KindForbidden)
			_, err = e.Signin.SetSettings(ctx, p, access.SigninSettings{Passkey: true, Password: on})
			wantKind(t, err, kernel.KindForbidden)
			if after, err := e.Signin.Settings(ctx); err != nil || after.Password != before.Password {
				t.Fatalf("settings = %+v, %v", after, err)
			}
		})
	}
}
