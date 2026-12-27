package access

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// EmailVerifyPath is the web app's page that verifies a pending email. The
// token travels in the fragment, so it never reaches a server log or a mail
// scanner's request.
const EmailVerifyPath = "/account/verify-email"

// EmailVerifyTTL is how long a verification link works.
const EmailVerifyTTL = 24 * time.Hour

// emailVerifyData is what a verification step remembers: the address it
// proves, alongside the account the step is bound to.
type emailVerifyData struct {
	Email string `json:"email"`
}

// SetEmail asks to make email the account's verified email for sign-in links
// and sharing. The address stays pending until the person opens the emailed
// link; the verified address keeps working meanwhile. The link works once,
// for EmailVerifyTTL, and names this account and address.
func (s *Signin) SetEmail(ctx context.Context, account kernel.OwnerID, email string) error {
	addr, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	if !s.mailReady() {
		// Local setups need no email; an address can only become identity
		// through a verification email, so without a mailer it stays unset.
		return kernel.Unavailable("this server can't send email").WithFix("ask your admin to set up email")
	}
	var token string
	var send bool
	var refund func() // set once the email is counted
	err = s.d.Store.InTx(ctx, func(r Repo) error {
		acct, err := r.Account(ctx, account)
		if err != nil {
			return err
		}
		// Keeping the current address sends nothing, so the email limit never blocks cancelling a change.
		if acct.Email == addr {
			if acct.PendingEmail != "" {
				return r.SetPendingAccountEmail(ctx, account, "")
			}
			return nil
		}
		// Counted before it is sent, so requests at once can't all pass.
		if refund == nil {
			var ok bool
			if refund, ok = s.tries.take(verifyKey(account), emailsPerWindow); !ok {
				return errSlowDown(s.tries.left(verifyKey(account)))
			}
		}
		if err := s.checkVerifiedFree(ctx, r, account, addr); err != nil {
			return err
		}
		if err := r.SetPendingAccountEmail(ctx, account, addr); err != nil {
			return err
		}
		token, err = s.addVerifyStep(ctx, r, account, addr)
		if err != nil {
			return err
		}
		send = true
		return nil
	})
	if err != nil && refund != nil {
		refund()
	}
	if err != nil || !send {
		return err
	}
	return s.sendVerifyEmail(ctx, addr, token)
}

// ResendVerification sends a new verification link to the pending address.
func (s *Signin) ResendVerification(ctx context.Context, account kernel.OwnerID) error {
	if !s.mailReady() {
		return kernel.Unavailable("this server can't send email").WithFix("ask your admin to set up email")
	}
	refund, ok := s.tries.take(verifyKey(account), emailsPerWindow)
	if !ok {
		return errSlowDown(s.tries.left(verifyKey(account)))
	}
	var token, addr string
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		acct, err := r.Account(ctx, account)
		if err != nil {
			return err
		}
		if acct.PendingEmail == "" {
			return kernel.Invalid("there is no email address waiting to be verified").WithFix("set an email address first")
		}
		if err := s.checkVerifiedFree(ctx, r, account, acct.PendingEmail); err != nil {
			return err
		}
		addr = acct.PendingEmail
		token, err = s.addVerifyStep(ctx, r, account, addr)
		return err
	})
	if err != nil {
		refund()
		return err
	}
	return s.sendVerifyEmail(ctx, addr, token)
}

// VerifyEmail proves a pending address with the single-use token from its
// email. The browser must be signed in to the account the address was set
// on: the link proves the address is reachable, not that whoever opened it
// owns the account it was added to. The token names the account and address;
// the address must still be that account's pending one, and another
// account's verified address is a Conflict.
func (s *Signin) VerifyEmail(ctx context.Context, viewer kernel.OwnerID, token string) error {
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		var data emailVerifyData
		st, err := s.takeVerifyStep(ctx, r, token, &data)
		if err != nil {
			return err
		}
		if viewer == "" || st.Account != viewer {
			return kernel.Forbidden("this verification link is for another account").
				WithFix("sign in to the account it was sent for, then open the link again")
		}
		acct, err := r.Account(ctx, st.Account)
		if err != nil {
			return errVerifyLinkUsed()
		}
		if data.Email == "" || acct.PendingEmail != data.Email {
			return errVerifyLinkUsed()
		}
		if err := s.checkVerifiedFree(ctx, r, acct.ID, data.Email); err != nil {
			return err
		}
		ok, err := r.VerifyAccountEmail(ctx, acct.ID, data.Email)
		if err != nil {
			return err
		}
		if !ok {
			return errVerifyLinkUsed()
		}
		return s.log(ctx, r, acct.ID, LogEmailChanged, nil, data.Email)
	})
	if err == nil {
		s.proved(ctx, viewer)
	}
	return err
}

// checkVerifiedFree refuses addr when another account has verified it. A
// pending address on another account never blocks it.
func (s *Signin) checkVerifiedFree(ctx context.Context, r Repo, account kernel.OwnerID, addr string) error {
	other, err := r.AccountByEmail(ctx, addr)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if other.ID != account {
		return kernel.Conflict("another account uses this email").WithFix("use another address")
	}
	return nil
}

// addVerifyStep stores a verification step through r, so it commits with the
// pending address it proves.
func (s *Signin) addVerifyStep(ctx context.Context, r Repo, account kernel.OwnerID, addr string) (string, error) {
	secret, st, err := s.makeStep(StepEmailVerify, account, "", emailVerifyData{Email: addr}, EmailVerifyTTL)
	if err != nil {
		return "", err
	}
	return secret, r.CreateStep(ctx, st)
}

func (s *Signin) takeVerifyStep(ctx context.Context, r Repo, token string, into *emailVerifyData) (*Step, error) {
	st, err := r.TakeStep(ctx, StepEmailVerify, kernel.HashSecret(strings.TrimSpace(token)))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, errVerifyLinkUsed()
	}
	if err != nil {
		return nil, err
	}
	if !s.d.Clock.Now().Before(st.ExpiresAt) {
		return nil, kernel.Unauthorized("this verification link expired").WithFix("ask for a new verification email")
	}
	if err := json.Unmarshal(st.Data, into); err != nil {
		return nil, kernel.Internal(err, "read verification step")
	}
	return st, nil
}

func errVerifyLinkUsed() error {
	return kernel.Unauthorized("this verification link was already used or never started").
		WithFix("ask for a new verification email")
}

func (s *Signin) sendVerifyEmail(ctx context.Context, addr, token string) error {
	link := s.d.WebURL + EmailVerifyPath + "#token=" + token
	return s.d.Mailer.Send(ctx, Mail{To: addr, Subject: "Verify your email for Cadenza", Text: emailVerifyText(addr, link, s.d.WebURL)})
}

func emailVerifyText(addr, link, server string) string {
	return fmt.Sprintf("Verify %s as the email for your Cadenza account at %s.\n\n"+
		"Open this link while signed in to that account to verify it. It works once, for 24 hours:\n\n%s\n\n"+
		"If you didn't ask for this, ignore this email: the address stays pending and can't be used.\n",
		addr, server, link)
}

func verifyKey(account kernel.OwnerID) string {
	return "verify:" + string(account)
}
