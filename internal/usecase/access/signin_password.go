package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (s *Signin) localMode() bool { return s.d.Local != nil && s.d.Local() }

// passwordAccount is the owner's account, if the password may be tried from
// c now: check the network before spending time on a password hash.
func (s *Signin) passwordAccount(ctx context.Context, c Client, owner kernel.OwnerID) (*Account, error) {
	if s.localMode() {
		st, err := s.settings(ctx, s.d.Store)
		if err != nil {
			return nil, err
		}
		if !s.passwordSource(c, st) {
			return nil, kernel.Forbidden("this Local server does not accept the password from this address").
				WithFix("sign in on the server's own computer (http://localhost), or connect from the phone app and approve its code " +
					"in Settings on a signed-in device, or on the server with `cadenza-server device approve <code>` " +
					"(Docker: `docker compose exec cadenza /cadenza-server device approve <code>`)")
		}
	}
	return s.passwordAttempt(ctx, c, owner)
}

func (s *Signin) passwordAttempt(ctx context.Context, c Client, owner kernel.OwnerID) (*Account, error) {
	acct, err := s.account(ctx, owner)
	if err != nil {
		return nil, err
	}
	if wait := s.passwordSlowed(acct.ID, c); wait > 0 {
		return nil, errSlowDown(wait)
	}
	return acct, nil
}

// checkPassword checks the owner's password against hash ("" matches
// nothing), counts a wrong one and answers it with wrong. Checks take turns,
// and each looks at the backoff again when its turn comes: passwords sent at
// once can't all pass it before the first is counted, and only one hash's
// memory is in use at a time.
func (s *Signin) checkPassword(ctx context.Context, c Client, acct *Account, password, hash string, wrong error) error {
	select {
	case s.passwordTurn <- struct{}{}:
		defer func() { <-s.passwordTurn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if wait := s.passwordSlowed(acct.ID, c); wait > 0 {
		return errSlowDown(wait)
	}
	if hash == "" || !VerifyPassword(password, hash) {
		return s.fail(ctx, acct, c, MethodPassword, wrong)
	}
	return nil
}

// SetupSession signs in the browser that just set the server up, so the
// person who made the owner is signed in without a password login. Its trust
// is the setup itself: the caller was on the server's own computer or held
// the setup token from the server's log, which in Local mode a password
// login from another device could not give; on a server set up by
// email, the emailed link proved the owner's address, so the session counts
// as an email sign-in. Call it only right after Setup or SetupOwner made the
// owner, in the same request.
func (s *Signin) SetupSession(ctx context.Context, c Client) (Grant, SigninOutput, error) {
	o, err := s.d.Store.GetOwner(ctx)
	if err != nil {
		return Grant{}, SigninOutput{}, err
	}
	acct, err := s.account(ctx, o.ID)
	if err != nil {
		return Grant{}, SigninOutput{}, err
	}
	method := MethodPassword
	if o.EmailSetup {
		method = MethodEmail
	}
	g, err := s.open(ctx, c, acct, method)
	if err != nil {
		return Grant{}, SigninOutput{}, err
	}
	return g, g.Output(), nil
}

// PasswordLogin signs the owner in with a password. A server upgraded
// from v0.1 (or set up with the setup token) keeps its password, with no
// second factor, until a passkey is added; then the password alone no longer
// signs in: it is off, or, when an admin turned passwords on, it needs the
// passkey too. An owner made by email setup is always in the second case,
// even after `cadenza-server owner reset-password` gave it a password.
func (s *Signin) PasswordLogin(ctx context.Context, c Client, password string) (Grant, SigninOutput, error) {
	o, err := s.d.Store.GetOwner(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return Grant{}, SigninOutput{}, kernel.Conflict("no owner password is set yet").WithFix("open the app to set it up")
	}
	if err != nil {
		return Grant{}, SigninOutput{}, err
	}
	acct, err := s.passwordAccount(ctx, c, o.ID)
	if err != nil {
		return Grant{}, SigninOutput{}, err
	}
	// An owner set up by email has no password; nothing matches it.
	if err := s.checkPassword(ctx, c, acct, password, o.PasswordHash, kernel.Unauthorized("wrong password")); err != nil {
		return Grant{}, SigninOutput{}, err
	}
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return Grant{}, SigninOutput{}, err
	}
	without, err := s.withoutPasskey(ctx, acct.ID)
	if err != nil {
		return Grant{}, SigninOutput{}, err
	}
	if out, err := passwordAfterCheck(st, o.EmailSetup, acct.Role, without); err != nil || out.SecondFactor != "" {
		return Grant{}, out, err
	}
	if c.token = s.presses.token(c, acct.ID, o.PasswordHash); c.token != "" {
		s.presses.turn.Lock()
		defer s.presses.turn.Unlock()
	}
	g, err := s.open(ctx, c, acct, MethodPassword)
	if err != nil {
		return Grant{}, SigninOutput{}, err
	}
	s.tries.clear(failKey(acct.ID, c.IP))
	return g, g.Output(), nil
}

// passwordAfterCheck is what a right password leads to: a sign-in (zero
// output, no error), a second step with the passkey, or a refusal. An owner
// made by email setup never gets the v0.1 password-only path: its password
// works only while an admin allows passwords, and with a passkey.
func passwordAfterCheck(st Settings, emailSetup bool, role AccountRole, withoutPasskey bool) (SigninOutput, error) {
	switch {
	case st.SSO.Only && st.SSO.On && role != AccountOwner:
		return SigninOutput{}, kernel.Forbidden("this server signs in with SSO only").WithFix("use Continue with %s", st.SSO.Name)
	case emailSetup && !st.Password:
		return SigninOutput{}, kernel.Forbidden("passwords are off on this server").
			WithFix("sign in with the code emailed to you, or a passkey")
	case emailSetup && withoutPasskey:
		return SigninOutput{}, kernel.Forbidden("the password needs a passkey too").
			WithFix("sign in with the code emailed to you, then add a passkey in Settings")
	case !withoutPasskey && st.Password:
		return SigninOutput{SecondFactor: MethodPasskey}, nil
	case !withoutPasskey:
		return SigninOutput{}, kernel.Forbidden("sign in with your passkey").
			WithFix("use Continue with a passkey; the password alone stopped working when you added one")
	}
	return SigninOutput{}, nil
}
