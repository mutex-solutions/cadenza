package access

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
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

// NewcomersCanJoin reports whether somebody with no account and no invite gets
// one by signing in: with an emailed code where sign-up is open, or with
// company SSO.
func (s *Signin) NewcomersCanJoin(ctx context.Context) (bool, error) {
	if s.localMode() {
		return false, nil
	}
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return false, err
	}
	return s.d.SSO != nil && st.Allows(MethodSSO, AccountMember) ||
		s.d.OpenSignup && s.mailReady() && st.Allows(MethodEmail, AccountMember), nil
}

// OnSignUp sets what runs once an open sign-up made an account, such as
// recording that the person accepted the terms (they did so when they asked
// for the code). It runs for each sign-in that finished an open sign-up,
// including one that lost a race to make the account, so it must be safe
// to repeat. Set it before the server serves.
func (s *Signin) OnSignUp(f func(ctx context.Context, id kernel.OwnerID) error) { s.onSignUp = f }

// joinable reports whether a new address may sign up now: only once the
// server has its owner. Before the owner (CADENZA_OWNER_EMAIL) claims it,
// nobody else makes an account.
func (s *Signin) joinable(ctx context.Context, r Repo) (bool, error) {
	err := s.noOwnerYet(ctx, r)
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
// until the hour is over; sign-up in the browser is not affected.
const AppSignupsPerHour = 100

// AppSignupsPerAddress is one client address's share of AppSignupsPerHour, so
// that one caller can't use up everybody's.
const AppSignupsPerAddress = 5

// appSignups counts sign-up emails the phone app's requests started this
// hour. Only counted ones enter from and mails, so neither holds more than
// the cap.
type appSignups struct {
	mu    sync.Mutex
	start time.Time
	n     int
	from  map[string]int
	mails map[string]bool // the addresses counted; asking again costs nothing
	// told is whether onFull ran this hour; refused counts, since the server
	// started, the ones refused because the hour's were used.
	told    bool
	refused atomic.Int64
	onFull  func()
	// The same for the ones refused because their address used its own.
	toldAddress    bool
	refusedAddress atomic.Int64
	onAddressFull  func()
}

// OnAppSignupsFull sets what runs, once an hour at most, when a sign-up from
// the phone app is refused because AppSignupsPerHour are used. Set it before
// the server serves.
func (s *Signin) OnAppSignupsFull(f func()) { s.appJoins.onFull = f }

// AppSignupsRefused is how many sign-ups from the phone app were refused
// since the server started because AppSignupsPerHour were used (for metrics
// and alerts).
func (s *Signin) AppSignupsRefused() int64 { return s.appJoins.refused.Load() }

// OnAppSignupsAddressFull sets what runs, once an hour at most, when a
// sign-up from the phone app is refused because its address used its
// AppSignupsPerAddress. Set it before the server serves.
func (s *Signin) OnAppSignupsAddressFull(f func()) { s.appJoins.onAddressFull = f }

// AppSignupsRefusedForAddress is how many sign-ups from the phone app were
// refused since the server started because their address used its
// AppSignupsPerAddress (for metrics). Behind a proxy the server doesn't
// trust, every person has the proxy's address.
func (s *Signin) AppSignupsRefusedForAddress() int64 { return s.appJoins.refusedAddress.Load() }

// allow counts one for email from ip at now, false once the hour's or ip's
// are used. An email counted this hour passes without counting again: a
// person who asks for a second code takes nobody's place.
func (a *appSignups) allow(ip, email string, now time.Time) bool {
	key := ipkey.Key(ip)
	a.mu.Lock()
	defer a.mu.Unlock()
	if now.Sub(a.start) >= time.Hour {
		a.start, a.n, a.from, a.told, a.toldAddress = now, 0, map[string]int{}, false, false
		a.mails = map[string]bool{}
	}
	if a.mails[email] {
		return true
	}
	if a.n >= AppSignupsPerHour {
		a.refused.Add(1)
		if !a.told && a.onFull != nil {
			a.onFull()
		}
		a.told = true
		return false
	}
	if a.from[key] >= AppSignupsPerAddress {
		a.refusedAddress.Add(1)
		if !a.toldAddress && a.onAddressFull != nil {
			a.onAddressFull()
		}
		a.toldAddress = true
		return false
	}
	a.n++
	a.from[key]++
	a.mails[email] = true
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
	if err := s.emailSignInAllowed(ctx, s.d.Store); err != nil {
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
