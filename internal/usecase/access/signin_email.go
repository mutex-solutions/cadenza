package access

import (
	"context"
	"fmt"
	"net/mail"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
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

// emailLinkData is what a sign-in step remembers: the verified address the
// link was sent to, so finishing checks the account still uses it. An invite
// sign-up also carries the invite token.
type emailLinkData struct {
	Email       string `json:"email"`
	InviteToken string `json:"invite_token,omitempty"`
}

// EmailLink sends a one-time link to the address if it belongs to an
// account that may sign in this way. Only a verified address matches. The
// answer is the same either way, so it never says whether an account exists
// (ADR-0015 §3). The link works in the browser that asked (c.Binding) for
// 10 minutes.
func (s *Signin) EmailLink(ctx context.Context, c Client, email string) error {
	addr, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	if !s.mailReady() {
		return kernel.Unavailable("this server can't send email").WithFix("sign in another way, or ask your admin to set up email")
	}
	if c.Binding == "" {
		return kernel.Invalid("this browser has no sign-in cookie").WithFix("allow cookies for this site and try again")
	}
	if s.tries.over("link:"+addr, emailsPerWindow) {
		return nil
	}
	s.tries.add("link:" + addr)
	acct, err := s.d.Store.AccountByEmail(ctx, addr)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	st, err := s.settings(ctx, s.d.Store)
	if err != nil || !st.Allows(MethodEmail, acct.Role) {
		return err
	}
	token, err := s.newStep(ctx, StepEmailLink, acct.ID, c.Binding, emailLinkData{Email: addr}, EmailLinkTTL)
	if err != nil {
		return err
	}
	link := s.d.BaseURL + EmailLinkPath + "#token=" + token
	return s.d.Mailer.Send(ctx, Mail{To: addr, Subject: "Sign in to Cadenza", Text: emailLinkText(link, s.d.BaseURL, c)})
}

func emailLinkText(link, server string, c Client) string {
	return fmt.Sprintf("Someone asked to sign in to Cadenza at %s as you, from %s (%s).\n\n"+
		"Open this link in the same browser to sign in. It works once, for 10 minutes:\n\n%s\n\n"+
		"If it wasn't you, ignore this email: nobody can use the link from another browser.\n",
		server, accessdomain.DeviceName(c.UserAgent), c.IP, link)
}

// InviteEmailLink emails the invited address a one-time link that finishes
// making its account. The link is bound to this browser like a sign-in link;
// the click proves the address, so the account is verified when it is made.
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
	data := emailLinkData{Email: email, InviteToken: inviteToken}
	secret, err := s.newStep(ctx, StepEmailLink, "", c.Binding, data, EmailLinkTTL)
	if err != nil {
		return err
	}
	link := s.d.BaseURL + EmailLinkPath + "#token=" + secret + "&invite=" + url.QueryEscape(inviteToken)
	return s.d.Mailer.Send(ctx, Mail{To: email, Subject: "Make your Cadenza account", Text: inviteLinkText(link, s.d.BaseURL)})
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

func inviteLinkText(link, server string) string {
	return fmt.Sprintf("You were invited to Cadenza at %s.\n\n"+
		"Open this link in the same browser to make your account. It works once, for 10 minutes:\n\n%s\n\n"+
		"If you didn't ask for this, ignore this email: no account is made.\n",
		server, link)
}

// EmailLinkFinish signs in with a link's token, in the browser that asked.
// An invite sign-up makes the account first, after the link proves its
// address.
func (s *Signin) EmailLinkFinish(ctx context.Context, c Client, token string) (Grant, error) {
	var data emailLinkData
	st, err := s.takeStep(ctx, s.d.Store, StepEmailLink, token, c.Binding, &data)
	if err != nil {
		return Grant{}, err
	}
	var acct *Account
	if data.InviteToken != "" {
		if s.d.Invites == nil {
			return Grant{}, kernel.Unavailable("invites are not available on this server")
		}
		// Re-check before AcceptInvite creates the account and closes the
		// invite: otherwise a server switched to SSO-only or with email links
		// off between sending and opening the link would strand the account.
		if err := s.emailSignInAllowed(ctx); err != nil {
			return Grant{}, err
		}
		created, err := s.d.Invites.AcceptInvite(ctx, data.InviteToken, data.Email, "")
		if err != nil {
			return Grant{}, err
		}
		if acct, err = s.account(ctx, created.ID); err != nil {
			return Grant{}, err
		}
	} else if acct, err = s.account(ctx, st.Account); err != nil {
		return Grant{}, err
	}
	if data.Email == "" || acct.Email != data.Email {
		return Grant{}, kernel.Unauthorized("this sign-in email is no longer verified").
			WithFix("sign in again with your current email")
	}
	if err := s.allowed(ctx, acct, MethodEmail); err != nil {
		return Grant{}, err
	}
	return s.open(ctx, c, acct, MethodEmail)
}
