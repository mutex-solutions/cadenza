package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// PasswordLogin signs the owner in with a password (R48). A server upgraded
// from v0.1 keeps its password, with no second factor, until a passkey is
// added; then the password alone no longer signs in: it is off, or, when an
// admin turned passwords on, it needs the passkey too.
func (s *Signin) PasswordLogin(ctx context.Context, c Client, password string) (Grant, spec.SigninOutput, error) {
	o, err := s.d.Store.GetOwner(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return Grant{}, spec.SigninOutput{}, kernel.Conflict("no owner password is set yet").WithFix("open the app to set it up")
	}
	if err != nil {
		return Grant{}, spec.SigninOutput{}, err
	}
	acct, err := s.account(ctx, o.ID)
	if err != nil {
		return Grant{}, spec.SigninOutput{}, err
	}
	if s.slowed(acct.ID) {
		return Grant{}, spec.SigninOutput{}, errSlowDown()
	}
	if !VerifyPassword(password, o.PasswordHash) {
		return Grant{}, spec.SigninOutput{}, s.fail(ctx, acct, c, spec.MethodPassword, kernel.Unauthorized("wrong password"))
	}
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return Grant{}, spec.SigninOutput{}, err
	}
	without, err := s.withoutPasskey(ctx, acct.ID)
	if err != nil {
		return Grant{}, spec.SigninOutput{}, err
	}
	switch {
	case st.SSO.Only && st.SSO.On && acct.Role != AccountOwner:
		return Grant{}, spec.SigninOutput{}, kernel.Forbidden("this server signs in with SSO only").WithFix("use Continue with %s", st.SSO.Name)
	case !without && st.Password:
		return Grant{}, spec.SigninOutput{SecondFactor: spec.MethodPasskey}, nil
	case !without:
		return Grant{}, spec.SigninOutput{}, kernel.Forbidden("sign in with your passkey").
			WithFix("use Continue with a passkey; the password alone stopped working when you added one")
	}
	g, err := s.open(ctx, c, acct, spec.MethodPassword)
	if err != nil {
		return Grant{}, spec.SigninOutput{}, err
	}
	return g, g.Output(), nil
}
