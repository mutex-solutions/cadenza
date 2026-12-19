package access

import (
	"context"
	"encoding/json"
	"net/mail"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// EmailLinkPath is the web app's page that finishes an email link. The token
// travels in the fragment, so it never reaches a server log or a mail
// scanner's request.
const EmailLinkPath = "/signin/email"

// NormalizeEmail returns a lowercased address, or an Invalid error.
func NormalizeEmail(email string) (string, error) {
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
}

// EmailLink emails a 6-digit code, and to a browser a link, that sign in to
// the account with this verified address, if it may sign in this way. The
// answer is the same either way, so it never says whether an account
// exists (ADR-0015 §3): an unknown address gets an attempt that no code
// matches, and no email. A browser's attempt finishes only in that browser
// (c.Binding); an app's (app true) only through the app's token exchange.
// Both work once, for 10 minutes.
func (s *Signin) EmailLink(ctx context.Context, c Client, email string, app bool) (EmailCodeSent, error) {
	addr, err := NormalizeEmail(email)
	if err != nil {
		return EmailCodeSent{}, err
	}
	if !s.mailReady() {
		return EmailCodeSent{}, kernel.Unavailable("this server can't send email").WithFix("sign in another way, or ask your admin to set up email")
	}
	binding := c.Binding
	if app {
		binding = ""
	} else if binding == "" {
		return EmailCodeSent{}, kernel.Invalid("this browser has no sign-in cookie").WithFix("allow cookies for this site and try again")
	}
	// Counted per address whether or not it has an account, so the limit
	// says nothing about which addresses exist.
	if s.tries.over("link:"+addr, emailsPerWindow) {
		return EmailCodeSent{}, errSlowDown()
	}
	s.tries.add("link:" + addr)
	a := emailAttempt{purpose: CodeSignin, email: addr, binding: binding, data: emailLinkData{}}
	acct, err := s.d.Store.AccountByEmail(ctx, addr)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return EmailCodeSent{}, err
	}
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return EmailCodeSent{}, err
	}
	if acct != nil && st.Allows(MethodEmail, acct.Role) {
		a.account, a.deliver = acct.ID, true
	}
	is, err := s.issueEmailCode(ctx, c, a)
	if err != nil {
		return EmailCodeSent{}, err
	}
	link := ""
	if !app {
		link = s.d.WebURL + EmailLinkPath + "#token=" + is.link
	}
	m := Mail{To: addr, Subject: "Your Cadenza sign-in code", Text: signinCodeText(is.code, link, s.d.WebURL, c)}
	return is.sent, s.mail(ctx, m, a.deliver)
}

// InviteEmailLink emails the invited address a one-time link that finishes
// making its account. The link is bound to this browser like a sign-in link;
// the click proves the address, so the account is verified when it is made.
// The invite page has no place to type a code, so its email has the link
// only.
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
	if err := s.emailSignInAllowed(ctx); err != nil {
		return err
	}
	if s.tries.over("link:"+email, emailsPerWindow) {
		return nil
	}
	s.tries.add("link:" + email)
	inviteToken := strings.TrimSpace(token)
	is, err := s.issueEmailCode(ctx, c, emailAttempt{purpose: CodeSignin, email: email, binding: c.Binding,
		data: emailLinkData{InviteToken: inviteToken}})
	if err != nil {
		return err
	}
	link := s.d.WebURL + EmailLinkPath + "#token=" + is.link + "&invite=" + url.QueryEscape(inviteToken)
	return s.mail(ctx, Mail{To: email, Subject: "Make your Cadenza account", Text: inviteLinkText(link, s.d.WebURL)}, true)
}

// emailSignInAllowed refuses email-link sign-in when an admin turned it off
// or left SSO as the only way in.
func (s *Signin) emailSignInAllowed(ctx context.Context) error {
	st, err := s.settings(ctx, s.d.Store)
	if err != nil {
		return err
	}
	if !st.Allows(MethodEmail, AccountMember) {
		return kernel.Forbidden("this server does not allow signing in this way").WithFix("use the sign-in your admin set up")
	}
	return nil
}

// EmailLinkFinish signs in with a link's token, in the browser that asked.
// An invite sign-up makes the account first, after the link proves its
// address.
func (s *Signin) EmailLinkFinish(ctx context.Context, c Client, token string) (Grant, error) {
	row, err := s.takeEmailLink(ctx, c, CodeSignin, token)
	if err != nil {
		return Grant{}, err
	}
	acct, err := s.emailAccount(ctx, row)
	if err != nil {
		return Grant{}, err
	}
	return s.open(ctx, c, acct, MethodEmail)
}

// EmailCodeSignin signs in with the code from the email, in the browser
// that asked for it, with the attempt id it was given.
func (s *Signin) EmailCodeSignin(ctx context.Context, c Client, attempt, code string) (Grant, error) {
	row, err := s.checkEmailCode(ctx, c, CodeSignin, attempt, code, false)
	if err != nil {
		return Grant{}, err
	}
	acct, err := s.emailAccount(ctx, row)
	if err != nil {
		return Grant{}, err
	}
	return s.open(ctx, c, acct, MethodEmail)
}

// emailAccount is the account a used-up sign-in attempt proved, made first
// for an invite. An attempt for an address with no account proves nothing:
// it answers like a wrong code.
func (s *Signin) emailAccount(ctx context.Context, row *EmailCode) (*Account, error) {
	var data emailLinkData
	if err := json.Unmarshal(row.Data, &data); err != nil {
		return nil, kernel.Internal(err, "read email code")
	}
	var acct *Account
	var err error
	switch {
	case data.InviteToken != "":
		if acct, err = s.acceptInvite(ctx, data.InviteToken, row.Email); err != nil {
			return nil, err
		}
	case row.Account == "":
		return nil, errWrongEmailCode(EmailCodeTries - row.Tries)
	default:
		if acct, err = s.account(ctx, row.Account); err != nil {
			return nil, err
		}
	}
	if row.Email == "" || acct.Email != row.Email {
		return nil, kernel.Unauthorized("this sign-in email is no longer verified").
			WithFix("sign in again with your current email")
	}
	if err := s.allowed(ctx, acct, MethodEmail); err != nil {
		return nil, err
	}
	return acct, nil
}

// acceptInvite makes the invited account once an email proved its address.
func (s *Signin) acceptInvite(ctx context.Context, token, email string) (*Account, error) {
	if s.d.Invites == nil {
		return nil, kernel.Unavailable("invites are not available on this server")
	}
	// Re-check before AcceptInvite creates the account and closes the
	// invite: otherwise a server switched to SSO-only or with email links
	// off between sending and opening the link would strand the account.
	if err := s.emailSignInAllowed(ctx); err != nil {
		return nil, err
	}
	created, err := s.d.Invites.AcceptInvite(ctx, token, email, "")
	if err != nil {
		return nil, err
	}
	return s.account(ctx, created.ID)
}
