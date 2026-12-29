package access_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The web app has words for each code. A refusal without its code can only
// say that something went wrong.
func TestARefusedCompanySignInNamesItsCode(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	want := func(why string, err error, code string) {
		t.Helper()
		if !kernel.HasReason(err, code) {
			t.Errorf("%s: want the code %s, got %v", why, code, err)
		}
	}
	// started is the state of a sign-in that waits for the provider's answer.
	started := func() string {
		t.Helper()
		out, err := e.sg.SSOStart(ctx, browser(), nil, access.SSOStartInput{})
		must(t, err)
		u, _ := url.Parse(out.URL)
		return u.Query().Get("state")
	}

	e.sso.claims.Nonce = "a nonce from another attempt"
	_, _, err := ssoRound(t, e, browser(), nil, "good-code")
	want("an answer for another attempt", err, kernel.ReasonSSOOtherAnswer)
	e.sso.claims.Nonce = ""

	e.sso.claims.Issuer = "https://evil.example.com"
	_, _, err = ssoRound(t, e, browser(), nil, "good-code")
	want("an answer of another provider", err, kernel.ReasonSSOOtherAnswer)
	e.sso.claims.Issuer = issuer

	other := browser()
	other.Binding = "another browser"
	_, _, err = e.sg.SSOFinish(ctx, other, started(), "good-code")
	want("another browser", err, kernel.ReasonSigninElsewhere)

	_, _, err = e.sg.SSOFinish(ctx, browser(), "a state nobody started", "good-code")
	want("a state nobody started", err, kernel.ReasonSigninUsed)

	state := started()
	e.Clock.Advance(access.EmailLinkTTL)
	_, _, err = e.sg.SSOFinish(ctx, browser(), state, "good-code")
	want("an answer that comes too late", err, kernel.ReasonSigninExpired)

	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "boss@acme.dev"))
	must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)))
	e.sso.claims.Email, e.sso.claims.Subject = "boss@acme.dev", "sub-boss"
	_, _, err = ssoRound(t, e, browser(), nil, "good-code")
	want("an account with that email", err, kernel.ReasonSSOAccountExists)

	e.sso.claims.Email, e.sso.claims.Subject = "mai@acme.dev", "sub-mai"
	g, _, err := ssoRound(t, e, browser(), nil, "good-code")
	must(t, err)
	must(t, e.Accounts.Suspend(ctx, e.owner.Owner, g.Device.Account, account.SuspendInput{Suspended: true}))
	_, _, err = ssoRound(t, e, browser(), nil, "good-code")
	want("a suspended account", err, kernel.ReasonSuspended)

	state = started()
	s, err := e.sg.Settings(ctx)
	must(t, err)
	s.SSO.On = false
	_, err = e.sg.SetSettings(ctx, e.owner, s)
	must(t, err)
	_, _, err = e.sg.SSOFinish(ctx, browser(), state, "good-code")
	want("company sign-in turned off meanwhile", err, kernel.ReasonSSOOff)
	_, err = e.sg.SSOStart(ctx, browser(), nil, access.SSOStartInput{})
	want("company sign-in off", err, kernel.ReasonSSOOff)
}

// An account from before company sign-in, with nobody signed in. Its other ways
// in connect it, unless SSO only took them away: then only an admin can help.
// The owner keeps their other ways in and is told to use one.
func TestACompanySignInForAnUnconnectedAccountSaysWhatHelps(t *testing.T) {
	for _, tc := range []struct {
		role access.AccountRole
		only bool
		want string
		mail bool // an emailed code still signs the account in
	}{
		{access.AccountMember, false, kernel.ReasonSSOAccountExists, true},
		{access.AccountAdmin, false, kernel.ReasonSSOAccountExists, true},
		{access.AccountOwner, false, kernel.ReasonSSOAccountExists, true},
		{access.AccountMember, true, kernel.ReasonSSOOnly, false},
		{access.AccountAdmin, true, kernel.ReasonSSOOnly, false},
		{access.AccountOwner, true, kernel.ReasonSSOAccountExists, true},
	} {
		name := string(tc.role) + " with other ways in"
		if tc.only {
			name = string(tc.role) + " with SSO only"
		}
		t.Run(name, func(t *testing.T) {
			e := newSigninEnv(t)
			withSSO(t, e)
			const email = "early@acme.dev"
			if tc.role == access.AccountOwner {
				must(t, e.sg.SetEmail(ctx, e.owner.Owner, email))
				must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)))
			} else {
				acct := &access.Account{ID: "o_early", Email: email, Role: tc.role, CreatedAt: e.Clock.Now()}
				must(t, e.Store.Access().InTx(ctx, func(r access.Repo) error { return r.CreateSigninAccount(ctx, acct) }))
			}
			s, err := e.sg.Settings(ctx)
			must(t, err)
			s.SSO.Only = tc.only
			_, err = e.sg.SetSettings(ctx, e.owner, s)
			must(t, err)

			e.sso.claims.Email, e.sso.claims.Subject = email, "sub-early"
			_, _, err = ssoRound(t, e, browser(), nil, "good-code")
			wantKind(t, err, kernel.KindConflict)
			refusal, ok := errors.AsType[*kernel.Error](err)
			if !ok || refusal.Reason != tc.want || strings.HasPrefix(refusal.Fix, "Ask your admin") != (tc.want == kernel.ReasonSSOOnly) {
				t.Errorf("want the code %s, got %v", tc.want, err)
			}
			before := len(e.SigninMail.Sent())
			must(t, emailLink(e.sg, browser(), email))
			if sent := len(e.SigninMail.Sent()) > before; sent != tc.mail {
				t.Errorf("an emailed code was sent: %t, want %t", sent, tc.mail)
			}

			// Without a verified address the answer doesn't say that the account is there.
			e.sso.claims.EmailVerified = false
			_, _, err = ssoRound(t, e, browser(), nil, "good-code")
			if !kernel.HasReason(err, kernel.ReasonSSONoEmail) {
				t.Errorf("an unverified address: %v", err)
			}
		})
	}
}
