package access

import (
	"context"
	"errors"
	"net/mail"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// EmailLinkPath is the web app's page that finishes an email link. The token
// travels in the fragment, so it never reaches a server log or a mail
// scanner's request.
const EmailLinkPath = "/signin/email"

// NormalizeEmail returns a lowercased address, or an Invalid error.
func NormalizeEmail(email string) (string, error) {
	if err := kernel.CheckMailAddress(email); err != nil {
		return "", err
	}
	a, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil || a.Name != "" || len(a.Address) > 254 {
		return "", kernel.Invalid("enter an email like you@example.com")
	}
	return strings.ToLower(a.Address), nil
}

// emailLinkData is what a sign-in attempt remembers beyond its address: an
// invite sign-up carries the invite token.
type emailLinkData struct {
	InviteToken string `json:"invite_token,omitempty"`
	// ClaimOwner marks a sign-in of the configured owner address before the
	// server has an owner: finishing it makes the owner (claimOwner).
	ClaimOwner bool `json:"claim_owner,omitempty"`
	// SignUp marks a sign-in of an address with no account on a server open
	// to sign-up: finishing it makes a member account (signUp).
	SignUp bool `json:"sign_up,omitempty"`
}

// EmailLink emails a 6-digit code, and to a browser a link, that sign in to
// the account with this verified address, if it may sign in this way. The
// answer is the same either way, so it never says whether an account
// exists: an unknown address gets an attempt that no code
// matches, and no email. A browser's attempt finishes only in that browser
// (c.Binding); the phone app's (appKey, its own random key) only through the
// app's token exchange with the same key, and its email has no link. Both
// work once, for 10 minutes.
func (s *Signin) EmailLink(ctx context.Context, c Client, email, appKey string) (EmailCodeSent, error) {
	addr, err := NormalizeEmail(email)
	if err != nil {
		return EmailCodeSent{}, err
	}
	if !s.mailReady() {
		return EmailCodeSent{}, kernel.Unavailable("this server can't send email").WithFix("sign in another way, or ask your admin to set up email")
	}
	a := emailAttempt{purpose: CodeSignin, email: addr, bindingHash: bindingHash(c.Binding), app: appKey != "", data: emailLinkData{}}
	if a.app {
		if err := checkAppKey(appKey); err != nil {
			return EmailCodeSent{}, err
		}
		a.bindingHash = appBindingHash(appKey)
	} else if c.Binding == "" {
		return EmailCodeSent{}, kernel.Invalid("this browser has no sign-in cookie").WithFix("allow cookies for this site and try again")
	}
	if err := s.addressee(ctx, c, &a); err != nil {
		return EmailCodeSent{}, err
	}
	a.still = s.stillGets(addr, a.account)
	return s.sendEmailCode(ctx, c, a, func(is issuedCode) Mail {
		link := ""
		if !a.app {
			link = s.d.WebURL + EmailLinkPath + "#token=" + is.link
		}
		return Mail{To: addr, Subject: "Your Cadenza sign-in code", Text: signinCodeText(is.code, link, s.d.WebURL, c)}
	})
}

// addressee says whether a sign-in attempt's email goes out, and for which
// account: one with that verified address that may sign in this way, the
// owner address before anyone claimed the server, or, on a server open to
// sign-up, any other address. Either way the answer looks the same.
func (s *Signin) addressee(ctx context.Context, c Client, a *emailAttempt) error {
	if err := s.whoGets(ctx, s.d.Store, a); err != nil {
		return err
	}
	// The phone app's requests have the hour's caps (AppSignupsPerHour,
	// AppSignupsPerAddress).
	if a.app && a.data == any(emailLinkData{SignUp: true}) && !s.appJoins.allow(c.IP, a.email, s.d.Clock.Now()) {
		a.deliver, a.data = false, emailLinkData{}
	}
	return nil
}

// whoGets is addressee as r has it, counting nothing.
func (s *Signin) whoGets(ctx context.Context, r Repo, a *emailAttempt) error {
	acct, err := r.AccountByEmail(ctx, a.email)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	if s.disabled(acct) {
		// A disabled account gets no code: the answer looks the same, and
		// signing in would be refused anyway.
		return nil
	}
	st, err := s.settings(ctx, r)
	if err != nil {
		return err
	}
	switch {
	case acct != nil && st.Allows(MethodEmail, acct.Role):
		a.account, a.deliver = acct.ID, true
	case acct == nil && a.email == s.d.OwnerEmail && st.Allows(MethodEmail, AccountOwner):
		unclaimed, err := s.ownerUnclaimed(ctx, r)
		if err != nil {
			return err
		}
		a.deliver, a.data = unclaimed, emailLinkData{ClaimOwner: unclaimed}
	case acct == nil && s.SignupOpen() && st.Allows(MethodEmail, AccountMember):
		// On an open server, once it has its owner.
		ready, err := s.joinable(ctx, r)
		if err != nil {
			return err
		}
		a.deliver, a.data = ready, emailLinkData{SignUp: ready}
	}
	return nil
}

// stillGets refuses a sign-in code for email that wouldn't be sent now, or
// whose account (whose), "" for none then, doesn't have the address any more.
func (s *Signin) stillGets(email string, whose kernel.OwnerID) func(context.Context, Repo) error {
	return func(ctx context.Context, r Repo) error {
		now := emailAttempt{email: email}
		err := s.whoGets(ctx, r, &now)
		if err == nil && (!now.deliver || whose != "" && now.account != whose) {
			err = kernel.Forbidden("this address gets no code now")
		}
		return err
	}
}

func (s *Signin) disabled(acct *Account) bool {
	return acct != nil && s.d.Gate != nil && s.d.Gate.Suspended(acct.ID)
}

// CanAcceptInvites checks the same email policy as the invite page.
func (s *Signin) CanAcceptInvites(ctx context.Context) (bool, error) {
	if !s.mailReady() {
		return false, nil
	}
	st, err := s.settings(ctx, s.d.Store)
	return st.Allows(MethodEmail, AccountMember), err
}

// InviteEmailLink emails the invited address a one-time link that finishes
// making its account. The link is bound to this browser like a sign-in link;
// the click proves the address, so the account is verified when it is made.
// The invite page has no place to type a code, so its email has the link
// only, and invites have their own purpose: asking to sign in never ends an
// invite's link. Asked twice at once, it emails one link, which keeps working.
func (s *Signin) InviteEmailLink(ctx context.Context, c Client, token string) error {
	if s.d.Invites == nil {
		return kernel.Unavailable("invites are not available on this server")
	}
	email, err := s.d.Invites.InviteEmail(ctx, token)
	if err != nil {
		return err
	}
	if !s.mailReady() {
		return kernel.Unavailable("this server can't send email").WithFix("sign in another way, or ask your admin to set up email")
	}
	if c.Binding == "" {
		return kernel.Invalid("this browser has no sign-in cookie").WithFix("allow cookies for this site and try again")
	}
	if err := s.emailSignInAllowed(ctx, s.d.Store); err != nil {
		return err
	}
	inviteToken := strings.TrimSpace(token)
	a := emailAttempt{purpose: CodeInvite, email: email, bindingHash: bindingHash(c.Binding), data: emailLinkData{InviteToken: inviteToken}, deliver: true,
		once: emailCodeResend, still: s.stillInvited(inviteToken)}
	_, err = s.sendEmailCode(ctx, c, a, func(is issuedCode) Mail {
		link := s.d.WebURL + EmailLinkPath + "#token=" + is.link + "&invite=" + url.QueryEscape(inviteToken)
		return Mail{To: email, Subject: "Make your Cadenza account", Text: inviteLinkText(link, s.d.WebURL)}
	})
	if kernel.Is(err, kernel.KindForbidden) || errors.Is(err, errEmailedAlready) {
		return nil // over the address's allowance, or just sent: the page says to check the inbox either way
	}
	return err
}

// emailSignInAllowed refuses email-link sign-in when an admin turned it off
// or left SSO as the only way in.
func (s *Signin) emailSignInAllowed(ctx context.Context, r Repo) error {
	st, err := s.settings(ctx, r)
	if err != nil {
		return err
	}
	if !st.Allows(MethodEmail, AccountMember) {
		return kernel.Forbidden("this server does not allow signing in this way").WithFix("use the sign-in your admin set up")
	}
	return nil
}

// stillInvited refuses the email with an invite's link once the invite is used
// or over, or people can't sign in by email.
func (s *Signin) stillInvited(token string) func(context.Context, Repo) error {
	return func(ctx context.Context, r Repo) error {
		if err := s.emailSignInAllowed(ctx, r); err != nil {
			return err
		}
		_, err := account.OpenInvite(ctx, r, kernel.HashSecret(token), s.d.Clock.Now())
		return err
	}
}

// EmailLinkFinish signs in with a link's token, in the browser that asked.
// An invite sign-up makes the account first, after the link proves its
// address.
func (s *Signin) EmailLinkFinish(ctx context.Context, c Client, token string) (Grant, error) {
	var g Grant
	finish := s.emailBrowser(ctx, c, &g)
	row, err := s.takeEmailLink(ctx, c, CodeSignin, token, finish)
	if row == nil && kernel.Is(err, kernel.KindUnauthorized) {
		_, err = s.takeEmailLink(ctx, c, CodeInvite, token, finish)
	}
	return s.finishBrowser(ctx, c, g, err)
}

// EmailCodeSignin signs in with the code from the email, in the browser
// that asked for it, with the attempt id it was given.
func (s *Signin) EmailCodeSignin(ctx context.Context, c Client, attempt, code string) (Grant, error) {
	var g Grant
	_, err := s.checkEmailCode(ctx, c, codeTry{purpose: CodeSignin, attempt: attempt, code: code}, s.emailBrowser(ctx, c, &g))
	return s.finishBrowser(ctx, c, g, err)
}

func (s *Signin) emailBrowser(ctx context.Context, c Client, g *Grant) emailFinish {
	return func(r Repo, b *eventlog.Batch, acct *Account, made bool) error {
		var err error
		*g, err = s.openBrowser(ctx, r, b, c, acct, MethodEmail)
		g.NewOwner = made
		return err
	}
}

func (s *Signin) newEmailAccount(ctx context.Context, email string, data emailLinkData) (*Account, bool, error) {
	switch {
	case data.InviteToken != "":
		acct, err := s.acceptInvite(ctx, data.InviteToken, email)
		return acct, false, err
	case data.ClaimOwner:
		return s.claimOwner(ctx, email)
	case data.SignUp:
		acct, err := s.signUp(ctx, email)
		return acct, false, err
	}
	return nil, false, errEmailCodeEnded()
}

// acceptInvite makes the invited account once an email proved its address.
func (s *Signin) acceptInvite(ctx context.Context, token, email string) (*Account, error) {
	if s.d.Invites == nil {
		return nil, kernel.Unavailable("invites are not available on this server")
	}
	// Re-check before AcceptInvite creates the account and closes the
	// invite: otherwise a server switched to SSO-only or with email links
	// off between sending and opening the link would strand the account.
	if err := s.emailSignInAllowed(ctx, s.d.Store); err != nil {
		return nil, err
	}
	created, err := s.d.Invites.AcceptInvite(ctx, token, email, "")
	if err != nil {
		return nil, err
	}
	return s.account(ctx, created.ID)
}
