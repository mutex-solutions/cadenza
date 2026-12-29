package access_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// signupEnv is a Public server with an owner, open to sign-up when open is
// set; joined records each account the sign-up hook saw.
type signupEnv struct {
	*testkit.Env
	sg     *access.Signin
	ownerT string
	mu     sync.Mutex
	joined []kernel.OwnerID
}

func newSignupEnv(t *testing.T, open bool) *signupEnv {
	t.Helper()
	e := testkit.New(t)
	_, tok := e.Public(t)
	se := &signupEnv{Env: e, ownerT: tok}
	se.sg = access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail,
		BaseURL: e.BaseURL, Gate: e.Accounts, Invites: e.Accounts, OpenSignup: open,
		Local: func() bool { return !e.Accounts.Public() }})
	se.sg.OnSignUp(func(_ context.Context, id kernel.OwnerID) error {
		se.mu.Lock()
		defer se.mu.Unlock()
		se.joined = append(se.joined, id)
		return nil
	})
	return se
}

func (e *signupEnv) accounts(t *testing.T) int {
	t.Helper()
	l, err := e.Accounts.Accounts(ctx, accessdomain.SingletonOwnerID)
	must(t, err)
	return len(l.Accounts)
}

// With open sign-up a new address gets a code, the account is made only
// once the code is used, and later sign-ins make nothing new.
func TestOpenSignupMakesTheAccountAfterTheCode(t *testing.T) {
	e := newSignupEnv(t, true)
	if !e.sg.SignupOpen() || e.sg.Signup() != access.SignupOpen {
		t.Fatal("sign-up is not open")
	}
	s, err := e.sg.EmailLink(ctx, browser(), " New@Example.com", "")
	must(t, err)
	if sent := e.SigninMail.Sent(); len(sent) != 1 || sent[0].To != "new@example.com" {
		t.Fatalf("sent %+v", sent)
	}
	if n := e.accounts(t); n != 1 {
		t.Fatalf("%d accounts before the code was used", n)
	}
	_, err = e.sg.EmailCodeSignin(ctx, browser(), s.Attempt, otherCode(mailCode(t, e.SigninMail)))
	wantKind(t, err, kernel.KindUnauthorized)
	if n := e.accounts(t); n != 1 {
		t.Fatalf("a wrong code made an account (%d)", n)
	}
	beforeMail := len(e.SigninMail.Sent())
	g, err := e.sg.EmailCodeSignin(ctx, browser(), s.Attempt, mailCode(t, e.SigninMail))
	wantNoDeviceNotice(t, e.SigninMail, beforeMail)
	if err != nil || !g.NeedsPasskey || g.NewOwner {
		t.Fatalf("first sign-in: %+v, %v", g, err)
	}
	a, err := e.Accounts.ByEmail(ctx, "new@example.com")
	if err != nil || a.ID != g.Device.Account || a.Role != account.RoleMember {
		t.Fatalf("account = %+v, %v (signed in as %s)", a, err, g.Device.Account)
	}
	if len(e.joined) != 1 || e.joined[0] != a.ID {
		t.Fatalf("hook saw %v", e.joined)
	}
}

// A new address's emailed link makes the account too; signing in again
// makes nothing new and runs no hook.
func TestOpenSignupByLink(t *testing.T) {
	e := newSignupEnv(t, true)
	must(t, emailLink(e.sg, browser(), "new@example.com"))
	g, err := e.sg.EmailLinkFinish(ctx, browser(), mailToken(t, e.SigninMail, access.EmailLinkPath))
	must(t, err)
	must(t, emailLink(e.sg, browser(), "new@example.com"))
	again, err := e.sg.EmailLinkFinish(ctx, browser(), mailToken(t, e.SigninMail, access.EmailLinkPath))
	if err != nil || again.Device.Account != g.Device.Account || len(e.joined) != 1 || e.accounts(t) != 2 {
		t.Fatalf("later sign-in: %+v, %v, hook %v", again, err, e.joined)
	}
}

// Asking for a code says nothing about whether the address has an account:
// the same answer and an email either way.
func TestOpenSignupAnswersAlikeForEveryAddress(t *testing.T) {
	e := newSignupEnv(t, true)
	e.Member(t, "mai@acme.dev", account.RoleMember)
	before := len(e.SigninMail.Sent()) // Member already signed in.
	known, err := e.sg.EmailLink(ctx, browser(), "mai@acme.dev", "")
	must(t, err)
	b := browser()
	b.Binding = "cookie-2"
	unknown, err := e.sg.EmailLink(ctx, b, "nobody@acme.dev", "")
	must(t, err)
	if known.Attempt == "" || unknown.Attempt == "" || known.Expires != unknown.Expires || known.ResendIn != unknown.ResendIn {
		t.Fatalf("answers differ: %+v / %+v", known, unknown)
	}
	sent := e.SigninMail.Sent()[before:]
	if len(sent) != 2 || sent[0].Subject != sent[1].Subject {
		t.Fatalf("sent %+v", sent)
	}
	// The email reads the same apart from its code and link.
	if strip(sent[0].Text) != strip(sent[1].Text) {
		t.Fatalf("emails differ:\n%s\n---\n%s", sent[0].Text, sent[1].Text)
	}
}

// strip drops the codes and tokens from an email's text.
func strip(text string) string {
	var out []string
	for _, f := range strings.Fields(text) {
		if strings.Contains(f, "#token=") || (len(f) == 6 && strings.Trim(f, "0123456789") == "") {
			continue
		}
		out = append(out, f)
	}
	return strings.Join(out, " ")
}

// Invite-only (the default) sends a new address nothing and makes nothing.
func TestInviteOnlySignupMakesNoAccount(t *testing.T) {
	e := newSignupEnv(t, false)
	if e.sg.SignupOpen() || e.sg.Signup() != access.SignupInvite {
		t.Fatal("sign-up is open")
	}
	s, err := e.sg.EmailLink(ctx, browser(), "new@example.com", "")
	must(t, err)
	if len(e.SigninMail.Sent()) != 0 {
		t.Fatal("a new address got an email")
	}
	_, err = e.sg.EmailCodeSignin(ctx, browser(), s.Attempt, "123456")
	wantKind(t, err, kernel.KindUnauthorized)
	if n := e.accounts(t); n != 1 || len(e.joined) != 0 {
		t.Fatalf("%d accounts, hook %v", n, e.joined)
	}
}

// Two codes for one new address used at once end in one account, both
// signed in.
func TestOpenSignupRace(t *testing.T) {
	e := newSignupEnv(t, true)
	a, b := browser(), browser()
	b.Binding = "cookie-2"
	sa, err := e.sg.EmailLink(ctx, a, "race@acme.dev", "")
	must(t, err)
	codeA := mailCode(t, e.SigninMail)
	sb, err := e.sg.EmailLink(ctx, b, "race@acme.dev", "")
	must(t, err)
	codeB := mailCode(t, e.SigninMail)
	var wg sync.WaitGroup
	grants := make([]access.Grant, 2)
	errs := make([]error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); grants[0], errs[0] = e.sg.EmailCodeSignin(ctx, a, sa.Attempt, codeA) }()
	go func() { defer wg.Done(); grants[1], errs[1] = e.sg.EmailCodeSignin(ctx, b, sb.Attempt, codeB) }()
	wg.Wait()
	must(t, errs[0])
	must(t, errs[1])
	if grants[0].Device.Account != grants[1].Device.Account || e.accounts(t) != 2 {
		t.Fatalf("grants: %+v / %+v, %d accounts", grants[0], grants[1], e.accounts(t))
	}
}

// The phone app signs up with its code through the token exchange.
func TestOpenSignupFromTheApp(t *testing.T) {
	e := newSignupEnv(t, true)
	app := access.Client{IP: "198.51.100.9"}
	s, err := e.sg.EmailLink(ctx, app, "phone@acme.dev", appKey)
	must(t, err)
	out, err := e.sg.AppToken(ctx, app, access.AppTokenInput{Grant: access.GrantEmailCode, Attempt: s.Attempt,
		Code: mailCode(t, e.SigninMail), AppKey: appKey})
	if err != nil || out.AccessToken == "" {
		t.Fatalf("app sign-up: %+v, %v", out, err)
	}
	a, err := e.Accounts.ByEmail(ctx, "phone@acme.dev")
	if err != nil || len(e.joined) != 1 || e.joined[0] != a.ID {
		t.Fatalf("account = %+v, %v, hook %v", a, err, e.joined)
	}
}

// Finishing re-checks the settings: with email sign-in turned off since
// the code was sent, no account is made.
func TestOpenSignupRechecksSettings(t *testing.T) {
	e := newSignupEnv(t, true)
	s, err := e.sg.EmailLink(ctx, browser(), "late@acme.dev", "")
	must(t, err)
	code := mailCode(t, e.SigninMail)
	owner, err := e.Access.Authenticate(ctx, e.ownerT)
	must(t, err)
	_, err = e.sg.SetSettings(ctx, owner, access.SigninSettings{Passkey: true, EmailLink: false})
	must(t, err)
	_, err = e.sg.EmailCodeSignin(ctx, browser(), s.Attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	if n := e.accounts(t); n != 1 {
		t.Fatalf("%d accounts", n)
	}
	_, err = e.sg.SetSettings(ctx, owner, access.SigninSettings{Passkey: true, EmailLink: true})
	must(t, err)
	_, err = e.sg.EmailCodeSignin(ctx, browser(), s.Attempt, code)
	must(t, err)
}

// Invites keep working on an open server, with the invite's role.
func TestInvitesWorkWithOpenSignup(t *testing.T) {
	e := newSignupEnv(t, true)
	owner, err := e.Access.Authenticate(ctx, e.ownerT)
	must(t, err)
	inv, err := e.Accounts.Invite(ctx, owner.Owner, account.InviteInput{Email: "boss@acme.dev", Role: account.RoleAdmin})
	must(t, err)
	must(t, e.sg.InviteEmailLink(ctx, browser(), strings.TrimPrefix(inv.Link, e.BaseURL+account.InvitePath)))
	g, err := e.sg.EmailLinkFinish(ctx, browser(), mailToken(t, e.SigninMail, access.EmailLinkPath))
	must(t, err)
	a, err := e.Accounts.ByEmail(ctx, "boss@acme.dev")
	if err != nil || a.ID != g.Device.Account || a.Role != account.RoleAdmin || len(e.joined) != 0 {
		t.Fatalf("invited account = %+v, %v, hook %v", a, err, e.joined)
	}
}

// Local mode ignores the setting, and a Public server still waiting for
// first-run setup makes no accounts.
func TestOpenSignupNeedsAPublicServerWithAnOwner(t *testing.T) {
	e := testkit.New(t)
	local := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Mailer: e.SigninMail, BaseURL: e.BaseURL,
		Invites: e.Accounts, OpenSignup: true, Local: localMode})
	if local.SignupOpen() || local.Signup() != access.SignupInvite {
		t.Fatal("Local mode is open to sign-up")
	}
	unset := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Mailer: e.SigninMail, BaseURL: e.BaseURL,
		Invites: e.Accounts, OpenSignup: true})
	must(t, emailLink(unset, browser(), "early@acme.dev"))
	if len(e.SigninMail.Sent()) != 0 {
		t.Fatal("a server without an owner sent a sign-up code")
	}
}

// While the owner address (CADENZA_OWNER_EMAIL) hasn't claimed the server,
// nobody else signs up; the owner address still gets its code.
func TestOpenSignupWaitsForTheOwnerClaim(t *testing.T) {
	e := testkit.New(t)
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Mailer: e.SigninMail, BaseURL: e.BaseURL,
		Invites: e.Accounts, Gate: e.Accounts, OpenSignup: true, OwnerEmail: "owner@acme.dev",
		Local: func() bool { return false }})
	must(t, emailLink(sg, browser(), "stranger@acme.dev"))
	if n := len(e.SigninMail.Sent()); n != 0 {
		t.Fatalf("a stranger got a sign-up code before the owner claimed the server (%d emails)", n)
	}
	must(t, emailLink(sg, browser(), "owner@acme.dev"))
	if sent := e.SigninMail.Sent(); len(sent) != 1 || sent[0].To != "owner@acme.dev" {
		t.Fatalf("the owner address: %+v", sent)
	}
}

// The phone app's requests carry no Turnstile check, so the accounts they may
// start for new addresses are capped per hour, server-wide; past it, the
// same answer and no email.
func TestAppSignupsAreCappedPerHour(t *testing.T) {
	e := newSignupEnv(t, true)
	told := 0
	e.sg.OnAppSignupsFull(func() { told++ })
	for i := 0; i < access.AppSignupsPerHour+3; i++ {
		app := access.Client{IP: fmt.Sprintf("198.51.%d.%d", i/250, i%250+1)}
		if _, err := e.sg.EmailLink(ctx, app, fmt.Sprintf("p%d@acme.dev", i), appKey); err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}
	if n := len(e.SigninMail.Sent()); n != access.AppSignupsPerHour {
		t.Fatalf("%d sign-up emails from the app, want %d", n, access.AppSignupsPerHour)
	}
	if n := e.sg.AppSignupsRefused(); told != 1 || n != 3 {
		t.Fatalf("three past the cap: told %d times, %d counted", told, n)
	}
	e.Clock.Advance(time.Hour)
	_, err := e.sg.EmailLink(ctx, access.Client{IP: "203.0.113.9"}, "later@acme.dev", appKey)
	must(t, err)
	if n := len(e.SigninMail.Sent()); n != access.AppSignupsPerHour+1 {
		t.Fatalf("after the hour: %d emails", n)
	}
}

// One address can't use up everybody's sign-ups from the app.
func TestAppSignupsAreCappedPerAddress(t *testing.T) {
	e := newSignupEnv(t, true)
	told := 0
	e.sg.OnAppSignupsAddressFull(func() { told++ })
	ask := func(ip, email string) {
		t.Helper()
		_, err := e.sg.EmailLink(ctx, access.Client{IP: ip}, email, appKey)
		must(t, err)
	}
	for i := range access.AppSignupsPerHour {
		ask("2001:db8:1:2::"+fmt.Sprint(i+1), fmt.Sprintf("bulk%d@acme.dev", i)) // one /64
	}
	if n := len(e.SigninMail.Sent()); n != access.AppSignupsPerAddress {
		t.Fatalf("%d sign-up emails for one address, want %d", n, access.AppSignupsPerAddress)
	}
	if n := e.sg.AppSignupsRefused(); n != 0 {
		t.Fatalf("%d counted against the server-wide cap, which one address did not reach", n)
	}
	// The operator can see it: behind a proxy the server doesn't trust, everybody shares these.
	if n := e.sg.AppSignupsRefusedForAddress(); told != 1 || n != int64(access.AppSignupsPerHour-access.AppSignupsPerAddress) {
		t.Fatalf("refused for their address: told %d times, %d counted", told, n)
	}
	ask("203.0.113.9", "someone@acme.dev")
	if n := len(e.SigninMail.Sent()); n != access.AppSignupsPerAddress+1 {
		t.Fatal("another address got no email")
	}
	e.Clock.Advance(time.Hour)
	for i := range access.AppSignupsPerAddress + 1 {
		ask("2001:db8:1:2::9", fmt.Sprintf("next%d@acme.dev", i))
	}
	if told != 2 {
		t.Fatalf("the next hour tells again, once: told %d times", told)
	}
}

// A person who asks for a second code takes nobody's place: one email
// address counts once an hour.
func TestAppSignupsCountAnEmailAddressOnce(t *testing.T) {
	e := newSignupEnv(t, true)
	office := access.Client{IP: "203.0.113.9"}
	for range access.AppSignupsPerAddress + 2 {
		_, err := e.sg.EmailLink(ctx, office, "slow@acme.dev", appKey)
		must(t, err)
		e.Clock.Advance(6 * time.Minute) // within what one address may be sent
	}
	_, err := e.sg.EmailLink(ctx, office, "colleague@acme.dev", appKey)
	must(t, err)
	sent := e.SigninMail.Sent()
	if got := sent[len(sent)-1].To; got != "colleague@acme.dev" {
		t.Fatalf("the colleague on the same address got no code; the last went to %s", got)
	}
	if n := e.sg.AppSignupsRefusedForAddress(); n != 0 {
		t.Fatalf("%d refused for the address", n)
	}
}
