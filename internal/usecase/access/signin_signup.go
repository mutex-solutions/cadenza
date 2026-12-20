package access

import (
	"context"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The sign-up modes (CADENZA_SIGNUP, Version.Signup).
const (
	SignupInvite = "invite" // only invited people get accounts
	SignupOpen   = "open"   // any address an emailed code proves gets one
)

// SignupOpen reports whether any address that proves itself with an emailed
// code gets an account: CADENZA_SIGNUP=open on a server in Public mode.
func (s *Signin) SignupOpen() bool { return s.d.OpenSignup && !s.localMode() }

// Signup is the sign-up mode in force: SignupOpen or SignupInvite.
func (s *Signin) Signup() string {
	if s.SignupOpen() {
		return SignupOpen
	}
	return SignupInvite
}

// OnSignUp sets what runs once an open sign-up made an account, such as
// recording that the person accepted the terms (they did so when they asked
// for the code). It runs for each sign-in that finished an open sign-up,
// including one that lost a race to make the account, so it must be safe
// to repeat. Set it before the server serves.
func (s *Signin) OnSignUp(f func(ctx context.Context, id kernel.OwnerID) error) { s.onSignUp = f }

// joinable reports whether a new address may sign up now: only once the
// server has its owner. Before the owner (CADENZA_OWNER_EMAIL) claims it,
// nobody else makes an account (review of #212).
func (s *Signin) joinable(ctx context.Context) (bool, error) {
	err := s.noOwnerYet(ctx)
	switch {
	case kernel.Is(err, kernel.KindConflict):
		return true, nil
	case err != nil:
		return false, err
	}
	return false, nil
}

// AppSignupsPerHour caps the accounts the phone app's sign-in may start for
// new addresses, server-wide: those requests have no Turnstile check (the
// app can't show one), so a script posing as the app could otherwise make
// accounts in bulk. Past it, new addresses get the same answer and no email
// until the hour is over; sign-up in the browser is not affected (review of
// #212, until App Attest and Play Integrity).
const AppSignupsPerHour = 30

// appSignups counts sign-up emails the phone app's requests started this hour.
type appSignups struct {
	mu    sync.Mutex
	start time.Time
	n     int
}

// allow counts one at now, false once the hour's are used.
func (a *appSignups) allow(now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if now.Sub(a.start) >= time.Hour {
		a.start, a.n = now, 0
	}
	if a.n >= AppSignupsPerHour {
		return false
	}
	a.n++
	return true
}

// signUp makes the member account an open sign-up's emailed code proved,
// or finds the one a sign-in racing it made. The server must still be open
// to sign-up and allow email sign-in, checked again because either may
// have changed since the code was sent.
func (s *Signin) signUp(ctx context.Context, email string) (*Account, error) {
	if !s.SignupOpen() {
		return nil, kernel.Forbidden("this server no longer lets anyone make an account").
			WithFix("ask the server's admin for an invite")
	}
	if s.d.Invites == nil {
		return nil, kernel.Unavailable("sign-up is not available on this server")
	}
	if err := s.emailSignInAllowed(ctx); err != nil {
		return nil, err
	}
	created, err := s.d.Invites.SignUp(ctx, email)
	if err != nil {
		return nil, err
	}
	acct, err := s.account(ctx, created.ID)
	if err != nil {
		return nil, err
	}
	if s.onSignUp != nil {
		if err := s.onSignUp(ctx, acct.ID); err != nil {
			return nil, err
		}
	}
	return acct, nil
}
