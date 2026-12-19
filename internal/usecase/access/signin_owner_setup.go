package access

import (
	"context"
	"net/url"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SetupEmailPath is the web app's page that finishes first-run setup from an
// emailed link. Like EmailLinkPath, the token travels in the fragment.
const SetupEmailPath = "/setup/email"

// SetupByEmail reports whether first-run setup is locked to the configured
// owner address (CADENZA_OWNER_EMAIL) and proven by an emailed link: in
// Local mode. A Public server with an owner address has no setup at all
// (ClaimByEmail).
func (s *Signin) SetupByEmail() bool { return s.d.OwnerEmail != "" && s.localMode() }

// ClaimByEmail reports whether the configured owner address becomes the
// owner the first time it signs in with an emailed code or link, whenever
// that is, instead of first-run setup: a Public server with
// CADENZA_OWNER_EMAIL. Until then the server works as usual and stays
// invite-only, so nobody else can sign in.
func (s *Signin) ClaimByEmail() bool { return s.d.OwnerEmail != "" && !s.localMode() }

// OwnerUnclaimed reports whether ClaimByEmail applies and the server has no
// owner yet.
func (s *Signin) OwnerUnclaimed(ctx context.Context) (bool, error) {
	if !s.ClaimByEmail() {
		return false, nil
	}
	err := s.noOwnerYet(ctx)
	if kernel.Is(err, kernel.KindConflict) {
		return false, nil
	}
	return err == nil, err
}

// claimOwner makes the configured owner address the owner, once an emailed
// code or link proved it, and returns the owner's account and whether this
// call made it. Two first sign-ins at once both end in the one owner. Any
// other address, an address that is no longer the configured one, or an
// owner with another address proves nothing.
func (s *Signin) claimOwner(ctx context.Context, email string) (*Account, bool, error) {
	if !s.ClaimByEmail() || email == "" || email != s.d.OwnerEmail {
		return nil, false, errNotOwnerEmail()
	}
	made := false
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		if _, err := r.GetOwner(ctx); err == nil || !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		now := s.d.Clock.Now()
		o := newOwnerRecord("", email, now)
		if err := r.CreateOwner(ctx, o); err != nil {
			return err
		}
		made = true
		return r.CreateSigninAccount(ctx, &Account{ID: o.ID, Email: email, Role: AccountOwner, CreatedAt: now})
	})
	if kernel.Is(err, kernel.KindConflict) {
		// Another first sign-in made the owner meanwhile.
		made, err = false, nil
	}
	if err != nil {
		return nil, false, err
	}
	o, err := s.d.Store.GetOwner(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, false, kernel.Unavailable("the server was busy making the owner").WithFix("sign in again")
	}
	if err != nil {
		return nil, false, err
	}
	acct, err := s.account(ctx, o.ID)
	if err != nil {
		return nil, false, err
	}
	if acct.Email != email {
		return nil, false, errNotOwnerEmail()
	}
	return acct, made, nil
}

// ErrNoSetup refuses first-run setup on a server whose owner address becomes
// the owner when it first signs in (ClaimByEmail).
func ErrNoSetup() error {
	return kernel.Forbidden("this server needs no setup: its owner address becomes the owner when it first signs in").
		WithFix("sign in with the owner's email address and the code it gets")
}

// errNotOwnerEmail refuses a link for an address that is no longer the
// configured one, without saying which address that is.
func errNotOwnerEmail() error {
	return kernel.Forbidden("this address can't set up this server").
		WithFix("use the email address this server's operator chose for its owner")
}

// SetupEmailLink emails the configured owner address a 6-digit code and a
// link that finish first-run setup in this browser, for 10 minutes. Any
// other address gets the same answer and no email, so the answer never
// says which address is the owner's.
func (s *Signin) SetupEmailLink(ctx context.Context, c Client, email string) (EmailCodeSent, error) {
	if s.ClaimByEmail() {
		return EmailCodeSent{}, ErrNoSetup()
	}
	if !s.SetupByEmail() {
		return EmailCodeSent{}, kernel.Forbidden("this server is set up with the setup token from its log, not by email").
			WithFix("enter the setup token on the setup page")
	}
	if err := s.noOwnerYet(ctx); err != nil {
		return EmailCodeSent{}, err
	}
	addr, err := NormalizeEmail(email)
	if err != nil {
		return EmailCodeSent{}, err
	}
	if !s.mailReady() {
		return EmailCodeSent{}, kernel.Unavailable("this server can't send email").WithFix("ask the server's operator to set up email (CADENZA_SMTP_URL)")
	}
	if c.Binding == "" {
		return EmailCodeSent{}, kernel.Invalid("this browser has no sign-in cookie").WithFix("allow cookies for this site and try again")
	}
	a := emailAttempt{purpose: CodeOwnerSetup, email: addr, bindingHash: bindingHash(c.Binding), deliver: addr == s.d.OwnerEmail}
	return s.sendEmailCode(ctx, c, a, func(is issuedCode) Mail {
		// The address rides in the fragment, which never reaches a server, so
		// the page the link opens can say where future sign-in emails will go.
		link := s.d.WebURL + SetupEmailPath + "#token=" + is.link + "&email=" + url.QueryEscape(addr)
		return Mail{To: addr, Subject: "Your code to set up Cadenza", Text: setupCodeText(is.code, link, s.d.WebURL, c)}
	})
}

// TakeSetupEmail uses up a setup link's token in the browser that asked for
// it and returns the address it proved. Call it only once the rest of the
// setup request is known to be valid: the link works once.
func (s *Signin) TakeSetupEmail(ctx context.Context, c Client, token string) (string, error) {
	if err := s.setupEmailNeeded(token); err != nil {
		return "", err
	}
	row, err := s.takeEmailLink(ctx, c, CodeOwnerSetup, token)
	if err != nil {
		return "", err
	}
	// The configured address may have changed since the link was sent.
	if row.Email != s.d.OwnerEmail {
		return "", errNotOwnerEmail()
	}
	return row.Email, nil
}

// TakeSetupCode uses up a setup attempt with the code from its email, in
// the browser that asked, and returns the address it proved. Call it only
// once the rest of the setup request is known to be valid. A code for any
// other address than the configured one answers like a wrong code.
func (s *Signin) TakeSetupCode(ctx context.Context, c Client, attempt, code string) (string, error) {
	if err := s.setupEmailNeeded(attempt); err != nil {
		return "", err
	}
	row, err := s.checkEmailCode(ctx, c, CodeOwnerSetup, attempt, code, "")
	if err != nil {
		return "", err
	}
	if row.Email != s.d.OwnerEmail {
		return "", errWrongEmailCode(EmailCodeTries - row.Tries)
	}
	return row.Email, nil
}

// setupEmailNeeded refuses setup by email on a token server, or without
// the email's link or attempt.
func (s *Signin) setupEmailNeeded(proof string) error {
	if !s.SetupByEmail() {
		return kernel.Forbidden("this server is set up with the setup token from its log, not by email")
	}
	if proof == "" {
		return kernel.Forbidden("setting up this server needs the code or link emailed to its owner").
			WithFix("enter the owner's email address on the setup page, then the code it sends")
	}
	return nil
}

// OwnerEmailDiffers reports the existing owner's verified address when an
// owner exists and it is not the configured one, so the server can say the
// setting no longer applies; "" otherwise.
func (s *Signin) OwnerEmailDiffers(ctx context.Context) (string, error) {
	if s.d.OwnerEmail == "" {
		return "", nil
	}
	o, err := s.d.Store.GetOwner(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	acct, err := s.account(ctx, o.ID)
	if err != nil {
		return "", err
	}
	if acct.Email == s.d.OwnerEmail {
		return "", nil
	}
	if acct.Email == "" {
		return "(none)", nil
	}
	return acct.Email, nil
}

// noOwnerYet refuses once first-run setup is done.
func (s *Signin) noOwnerYet(ctx context.Context) error {
	_, err := s.d.Store.GetOwner(ctx)
	if err == nil {
		return OwnerAlreadySet()
	}
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	return err
}
