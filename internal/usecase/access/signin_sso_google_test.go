package access_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const googleIssuer = "https://accounts.google.com"

// withGoogle turns company sign-in with Google on for these domains.
func withGoogle(t *testing.T, e *signinEnv, domains ...string) {
	t.Helper()
	_, err := e.sg.SetSettings(ctx, e.owner, access.SigninSettings{Passkey: true, EmailLink: true, SSO: &access.SSOSettingsView{
		On: true, Name: "Google", Issuer: googleIssuer + "/", ClientID: "cadenza", ClientSecret: "s3cret", Domains: domains}})
	must(t, err)
	e.sso.claims = access.SSOClaims{Issuer: googleIssuer, Subject: "sub-mai", Email: "mai@acme.dev", EmailVerified: true, Name: "Mai",
		HostedDomain: "acme.dev"}
}

// wantNotCompany checks the refusal of a Google account that is not the company's.
func wantNotCompany(t *testing.T, err error) {
	t.Helper()
	refusal, ok := errors.AsType[*kernel.Error](err)
	if !ok || refusal.Kind != kernel.KindForbidden || refusal.Reason != kernel.ReasonSSONotCompany ||
		!strings.Contains(refusal.Fix, "company's Google account") || !strings.Contains(refusal.Fix, "admin") {
		t.Fatalf("want a refusal that names the company's Google account and the admin, got %v", err)
	}
}

func TestGoogleGoesByTheCompanyAccount(t *testing.T) {
	for _, tc := range []struct {
		name, email, hd string
		domains         []string
		joins           bool
	}{
		{"the company account", "mai@acme.dev", "acme.dev", []string{"acme.dev"}, true},
		{"letters' case doesn't matter", "mai@acme.dev", "Acme.DEV", []string{"ACME.dev"}, true},
		{"the second of several domains", "mai@acme.org", "acme.org", []string{"acme.dev", "acme.org"}, true},
		{"the company's account with another address", "mai@other.dev", "acme.dev", []string{"acme.dev"}, true},
		{"a private account with a company address", "mai@acme.dev", "", []string{"acme.dev"}, false},
		{"another company's account", "mai@acme.dev", "other.dev", []string{"acme.dev", "acme.org"}, false},
		{"a domain under the company's", "mai@acme.dev", "sub.acme.dev", []string{"acme.dev"}, false},
		{"a domain that ends the same", "mai@acme.dev", "notacme.dev", []string{"acme.dev"}, false},
		{"no domains set", "mai@gmail.com", "", nil, true},
	} {
		// Google writes its issuer with and without https://.
		for _, iss := range []string{googleIssuer, "accounts.google.com"} {
			t.Run(tc.name+", "+iss, func(t *testing.T) {
				e := newSigninEnv(t)
				withGoogle(t, e, tc.domains...)
				e.sso.claims.Issuer, e.sso.claims.Email, e.sso.claims.HostedDomain = iss, tc.email, tc.hd
				g, _, err := ssoRound(t, e, browser(), nil, "good-code")
				if tc.joins {
					must(t, err)
					if g.Device.Account == e.owner.Owner {
						t.Fatal("joined the owner's account")
					}
					return
				}
				wantNotCompany(t, err)
				if e.sg.SSOJoined() != 0 {
					t.Fatal("an account was made")
				}
			})
		}
	}
}

// Both ways Google writes its issuer are the same person.
func TestGoogleIssuerSpellingsAreOnePerson(t *testing.T) {
	e := newSigninEnv(t)
	withGoogle(t, e, "acme.dev")
	e.sso.claims.Issuer = "accounts.google.com"
	first, _, err := ssoRound(t, e, browser(), nil, "good-code")
	must(t, err)
	e.sso.claims.Issuer = googleIssuer
	again, _, err := ssoRound(t, e, browser(), nil, "good-code")
	must(t, err)
	if again.Device.Account != first.Device.Account {
		t.Fatalf("two accounts for one person: %s and %s", first.Device.Account, again.Device.Account)
	}
}

// Only Google's own issuer may leave https:// out.
func TestGoogleIssuerIsNotTakenForAnotherProvider(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	e.sso.claims.Issuer = "accounts.google.com"
	_, _, err := ssoRound(t, e, browser(), nil, "good-code")
	if !kernel.HasReason(err, kernel.ReasonSSOOtherAnswer) {
		t.Fatalf("an answer from Google for another provider: %v", err)
	}
}

// Somebody who joined earlier is looked at again at the next sign-in. Nothing
// of theirs is deleted, and the email code still lets them in.
func TestGoogleLooksAgainAtWhoJoinedEarlier(t *testing.T) {
	e := newSigninEnv(t)
	withGoogle(t, e) // no domains yet: a private account may join
	e.sso.claims.HostedDomain = ""
	g, _, err := ssoRound(t, e, browser(), nil, "good-code")
	must(t, err)
	mai := g.Device.Account

	withGoogle(t, e, "acme.dev")
	e.sso.claims.HostedDomain = ""
	_, _, err = ssoRound(t, e, browser(), nil, "good-code")
	wantNotCompany(t, err)
	if acct, err := e.Store.Access().Account(ctx, mai); err != nil || acct.Email != "mai@acme.dev" {
		t.Fatalf("the account changed: %+v %v", acct, err)
	}
	if id, err := e.Store.Access().SSOAccount(ctx, googleIssuer, "sub-mai"); err != nil || id != mai {
		t.Fatalf("the company account is no longer connected: %s %v", id, err)
	}
	e.auth(t, g.Token) // the browser signed in before stays signed in
	before := len(e.SigninMail.Sent())
	if err := emailLink(e.sg, browser(), "mai@acme.dev"); err != nil || len(e.SigninMail.Sent()) != before+1 {
		t.Fatalf("no email code for them: %v", err)
	}

	e.sso.claims.HostedDomain = "acme.dev"
	again, _, err := ssoRound(t, e, browser(), nil, "good-code")
	if err != nil || again.Device.Account != mai {
		t.Fatalf("with the company account they are back: %+v %v", again, err)
	}
}

// The owner gets in with whatever Google account they connected, also with SSO
// only and right after saving a domain that is not theirs.
func TestGoogleNeverShutsTheOwnerOut(t *testing.T) {
	for _, only := range []bool{false, true} {
		for name, hd := range map[string]string{"private account": "", "another company's": "other.dev", "before a typo": "acme.dev"} {
			t.Run(fmt.Sprintf("%s, SSO only %t", name, only), func(t *testing.T) {
				e := newSigninEnv(t)
				withGoogle(t, e, "acme.dev")
				e.sso.claims.HostedDomain = hd
				s, err := e.sg.Settings(ctx)
				must(t, err)
				s.SSO.Only = only
				for i, domain := range []string{"acme.dev", "acme.typo"} {
					s.SSO.Domains = []string{domain}
					_, err = e.sg.SetSettings(ctx, e.owner, s)
					must(t, err)
					if i == 0 {
						_, _, err = ssoRound(t, e, browser(), e.owner, "good-code") // connects it
						must(t, err)
					}
					g, _, err := ssoRound(t, e, browser(), nil, "good-code")
					if err != nil || g.Device.Account != e.owner.Owner {
						t.Fatalf("the owner, with %s saved: %+v %v", domain, g, err)
					}
					if g, _, err = e.sg.PasswordLogin(ctx, browser(), "correct horse battery"); err != nil || g.Device.Account != e.owner.Owner {
						t.Fatalf("the owner's own way in, with %s saved: %v", domain, err)
					}
				}
				// Anybody else with such an account is refused, so the owner is the exception.
				e.sso.claims.Subject, e.sso.claims.Email = "sub-eve", "eve@acme.dev"
				_, _, err = ssoRound(t, e, browser(), nil, "good-code")
				wantNotCompany(t, err)
			})
		}
	}
}

// With every other provider the email's domain decides, whatever hd says.
func TestAnotherProviderGoesByTheEmail(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	e.sso.claims.HostedDomain = "other.dev"
	_, _, err := ssoRound(t, e, browser(), nil, "good-code")
	must(t, err)
	e.sso.claims.Subject, e.sso.claims.Email, e.sso.claims.HostedDomain = "sub-eve", "eve@other.dev", "acme.dev"
	_, _, err = ssoRound(t, e, browser(), nil, "good-code")
	if !kernel.HasReason(err, kernel.ReasonSSOMayNotJoin) {
		t.Fatalf("another domain's address: %v", err)
	}
}
