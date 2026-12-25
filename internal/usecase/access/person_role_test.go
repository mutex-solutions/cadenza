package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// A signed-in person's credential carries their account's role, read on
// each request: the owner is owner, a member is member, and a promoted or
// demoted account changes role on its next call.
func TestPersonCredentialHasAccountRole(t *testing.T) {
	e := testkit.New(t)
	owner, ownerTok := e.Public(t)
	mai, maiTok := e.Member(t, "mai@acme.dev", account.RoleMember)
	role := func(tok string) accessdomain.Role {
		t.Helper()
		p, err := e.Access.Authenticate(ctx, tok)
		if err != nil {
			t.Fatal(err)
		}
		return p.Role
	}
	if r := role(ownerTok); r != accessdomain.RoleOwner {
		t.Fatalf("the owner signs in as %q", r)
	}
	if r := role(maiTok); r != accessdomain.RoleMember {
		t.Fatalf("a member signs in as %q", r)
	}
	if err := e.Accounts.SetRole(ctx, owner, mai, account.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if r := role(maiTok); r != accessdomain.RoleAdmin {
		t.Fatalf("a promoted member is %q", r)
	}
	if err := e.Accounts.SetRole(ctx, owner, mai, account.RoleMember); err != nil {
		t.Fatal(err)
	}
	if r := role(maiTok); r != accessdomain.RoleMember {
		t.Fatalf("a demoted admin is still %q", r)
	}
}

// Sign-in settings are the whole server's: a member is refused even if a
// route let the call through.
func TestMemberCannotChangeSigninSettings(t *testing.T) {
	e := newSigninEnv(t)
	member := &accessdomain.Principal{Role: accessdomain.RoleMember, Owner: e.owner.Owner}
	in := access.SigninSettings{Passkey: true, SSO: &access.SSOSettingsView{On: true, Name: "Evil", Issuer: "https://evil.example",
		ClientID: "c", ClientSecret: "s"}}
	_, err := e.sg.SetSettings(ctx, member, in)
	wantKind(t, err, kernel.KindForbidden)
	_, err = e.sg.ChangeSettings(ctx, member, access.SigninSettingsChange{SSO: in.SSO})
	wantKind(t, err, kernel.KindForbidden)
	if _, err := e.sg.SetSettings(ctx, e.owner, in); err != nil {
		t.Fatalf("the owner: %v", err)
	}
}
