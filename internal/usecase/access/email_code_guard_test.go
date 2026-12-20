package access_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// otherBrowser is a second browser with its own sign-in cookie.
func otherBrowser() access.Client {
	c := browser()
	c.Binding = "cookie-2"
	return c
}

// Asking for a code from another browser, or the app, leaves this
// browser's code and link working; only this browser's own newer request
// replaces them.
func TestEmailCodeRequestLeavesOtherClientsAlone(t *testing.T) {
	e := codeEnv(t)
	attempt, code := e.ask(t, browser())
	link := linkToken(t, e.SigninMail)
	_, err := e.sg.EmailLink(ctx, access.Client{IP: "198.51.100.9"}, codeAddr, appKey)
	must(t, err)
	e.ask(t, otherBrowser())
	if _, err := e.sg.EmailLinkFinish(ctx, otherBrowser(), link); !kernel.Is(err, kernel.KindUnauthorized) ||
		!strings.Contains(err.Error(), "type the code there") {
		t.Fatalf("the link in another browser: %v", err)
	}
	if _, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, code); err != nil {
		t.Fatalf("this browser's code after other requests and the link elsewhere: %v", err)
	}
}

// A sign-in request never ends an invite's link: invites have their own
// purpose.
func TestSignInRequestLeavesInviteLinksAlone(t *testing.T) {
	e := testkit.New(t)
	ownerID, _ := e.Public(t)
	inv, err := e.Accounts.Invite(ctx, ownerID, account.InviteInput{Email: "mai@acme.dev"})
	must(t, err)
	c := access.Client{Binding: "invite-browser"}
	must(t, e.Signin.InviteEmailLink(ctx, c, strings.TrimPrefix(inv.Link, e.BaseURL+account.InvitePath)))
	link := mailToken(t, e.SigninMail, access.EmailLinkPath)
	if _, err := e.Signin.EmailLink(ctx, c, "mai@acme.dev", ""); err != nil {
		t.Fatal(err)
	}
	if g, err := e.Signin.EmailLinkFinish(ctx, c, link); err != nil || g.Device == nil {
		t.Fatalf("the invite link after a sign-in request: %v", err)
	}
}

// The phone app, which has no human check, gets fewer emails per address
// than a browser; both count against the same allowance.
func TestAppGetsFewerEmails(t *testing.T) {
	e := codeEnv(t)
	app := access.Client{IP: "198.51.100.9"}
	for range 2 {
		if _, err := e.sg.EmailLink(ctx, app, codeAddr, appKey); err != nil {
			t.Fatal(err)
		}
	}
	_, err := e.sg.EmailLink(ctx, app, codeAddr, appKey)
	wantKind(t, err, kernel.KindRateLimited)
	e.ask(t, browser())
	_, err = e.sg.EmailLink(ctx, browser(), codeAddr, "")
	wantKind(t, err, kernel.KindRateLimited)
}

// wrongTen makes ten wrong codes for codeAddr over two attempts and
// returns the last error.
func wrongTen(t *testing.T, e *signinEnv, sg *access.Signin) error {
	t.Helper()
	var err error
	for range 2 {
		s, err2 := sg.EmailLink(ctx, browser(), codeAddr, "")
		must(t, err2)
		code := mailCode(t, e.SigninMail)
		for range access.EmailCodeTries {
			_, err = sg.EmailCodeSignin(ctx, browser(), s.Attempt, otherCode(code))
		}
	}
	return err
}

// Ten wrong codes for an address lock its codes for an hour, then the next
// ten for a day. The lockout is in the store, so a restart keeps it; the
// emailed link keeps working, and a sign-in starts the count again.
func TestEmailCodeLockoutIsDurableAndEscalates(t *testing.T) {
	e := codeEnv(t)
	err := wrongTen(t, e, e.sg)
	wantRetryAfter(t, err, time.Hour)
	restarted := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail,
		BaseURL: origin, Gate: e.Accounts, Invites: e.Accounts})
	s, err := restarted.EmailLink(ctx, browser(), codeAddr, "")
	must(t, err)
	e.Clock.Advance(time.Minute)
	_, err = restarted.EmailCodeSignin(ctx, browser(), s.Attempt, mailCode(t, e.SigninMail))
	wantRetryAfter(t, err, 59*time.Minute)

	e.Clock.Advance(59 * time.Minute)
	if err := wrongTen(t, e, restarted); !kernel.Is(err, kernel.KindRateLimited) {
		t.Fatalf("the tenth wrong code after the first lockout: %v", err)
	}
	e.Clock.Advance(2 * time.Hour)
	s, err = restarted.EmailLink(ctx, browser(), codeAddr, "")
	must(t, err)
	_, err = restarted.EmailCodeSignin(ctx, browser(), s.Attempt, mailCode(t, e.SigninMail))
	wantKind(t, err, kernel.KindRateLimited) // the second lockout lasts a day
	if _, err := restarted.EmailLinkFinish(ctx, browser(), linkToken(t, e.SigninMail)); err != nil {
		t.Fatalf("the link while codes are locked: %v", err)
	}
	s, err = restarted.EmailLink(ctx, browser(), codeAddr, "")
	must(t, err)
	if _, err := restarted.EmailCodeSignin(ctx, browser(), s.Attempt, mailCode(t, e.SigninMail)); err != nil {
		t.Fatalf("a sign-in by link did not start the count again: %v", err)
	}
}

// countingStore records which storage calls signing in makes.
type countingStore struct {
	access.Store
	calls *[]string
}

func (s countingStore) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return s.Store.InTx(ctx, func(r access.Repo) error { return fn(countingRepo{Repo: r, calls: s.calls}) })
}

func (s countingStore) AccountByEmail(ctx context.Context, email string) (*access.Account, error) {
	*s.calls = append(*s.calls, "AccountByEmail")
	return s.Store.AccountByEmail(ctx, email)
}

func (s countingStore) SigninSettings(ctx context.Context) ([]byte, error) {
	*s.calls = append(*s.calls, "SigninSettings")
	return s.Store.SigninSettings(ctx)
}

// countingRepo records the calls made in a transaction.
type countingRepo struct {
	access.Repo
	calls *[]string
}

func (r countingRepo) note(name string) { *r.calls = append(*r.calls, name) }

func (r countingRepo) CountEmailSent(ctx context.Context, email, purpose string, now, windowStart time.Time) (int, time.Time, error) {
	r.note("CountEmailSent")
	return r.Repo.CountEmailSent(ctx, email, purpose, now, windowStart)
}

func (r countingRepo) RetireEmailCodes(ctx context.Context, email, purpose, bindingHash string, at time.Time) error {
	r.note("RetireEmailCodes")
	return r.Repo.RetireEmailCodes(ctx, email, purpose, bindingHash, at)
}

func (r countingRepo) CreateEmailCode(ctx context.Context, c *access.EmailCode) error {
	r.note("CreateEmailCode")
	return r.Repo.CreateEmailCode(ctx, c)
}

func (r countingRepo) AppendSecurity(ctx context.Context, e *access.SecurityEntry) error {
	r.note("AppendSecurity")
	return r.Repo.AppendSecurity(ctx, e)
}

func (r countingRepo) TryEmailCode(ctx context.Context, attemptHash, purpose string, now time.Time, maxTries int) (*access.EmailCode, error) {
	r.note("TryEmailCode")
	return r.Repo.TryEmailCode(ctx, attemptHash, purpose, now, maxTries)
}

func (r countingRepo) EmailCodeLockedUntil(ctx context.Context, email, purpose string) (time.Time, error) {
	r.note("EmailCodeLockedUntil")
	return r.Repo.EmailCodeLockedUntil(ctx, email, purpose)
}

func (r countingRepo) CountEmailCodeFailure(ctx context.Context, email, purpose string, now, since, quiet time.Time) (int, int, error) {
	r.note("CountEmailCodeFailure")
	return r.Repo.CountEmailCodeFailure(ctx, email, purpose, now, since, quiet)
}

func (r countingRepo) LockEmailCodes(ctx context.Context, email, purpose string, until time.Time) error {
	r.note("LockEmailCodes")
	return r.Repo.LockEmailCodes(ctx, email, purpose, until)
}

// Asking for a code, and typing a wrong one, does the same storage work
// whether or not the address has an account, so the time it takes says
// nothing about which addresses exist.
func TestEmailCodeWorkIsTheSameForUnknownAddresses(t *testing.T) {
	e := codeEnv(t)
	var calls []string
	sg := access.NewSignin(access.SigninDeps{Store: countingStore{Store: e.Store.Access(), calls: &calls}, Clock: e.Clock, Pub: e.Bus,
		Mailer: e.SigninMail, BaseURL: origin, Gate: e.Accounts, Invites: e.Accounts})
	work := func(addr string) ([]string, []string) {
		t.Helper()
		calls = nil
		s, err := sg.EmailLink(ctx, browser(), addr, "")
		must(t, err)
		ask := slices.Clone(calls)
		calls = nil
		_, err = sg.EmailCodeSignin(ctx, browser(), s.Attempt, "000000")
		if !kernel.Is(err, kernel.KindUnauthorized) {
			t.Fatalf("a wrong code for %s: %v", addr, err)
		}
		return ask, slices.Clone(calls)
	}
	knownAsk, knownWrong := work(codeAddr)
	unknownAsk, unknownWrong := work("nobody@example.com")
	if !slices.Equal(knownAsk, unknownAsk) || !slices.Equal(knownWrong, unknownWrong) {
		t.Fatalf("asking: %v and %v; a wrong code: %v and %v", knownAsk, unknownAsk, knownWrong, unknownWrong)
	}
	if !slices.Contains(knownAsk, "AppendSecurity") || !slices.Contains(knownWrong, "AppendSecurity") {
		t.Fatalf("no security log line: %v %v", knownAsk, knownWrong)
	}
}

// A disabled account gets no sign-in code: the answer is the one an
// unknown address gets, and no email goes out (QA F9).
func TestDisabledAccountGetsNoCode(t *testing.T) {
	e := testkit.New(t)
	ownerID, _ := e.Public(t)
	mai, _ := e.Member(t, "mai@acme.dev", account.RoleMember)
	must(t, e.Accounts.Suspend(ctx, ownerID, mai, account.SuspendInput{Suspended: true}))
	sent := len(e.SigninMail.Sent())
	out, err := e.Signin.EmailLink(ctx, access.Client{Binding: "b"}, "mai@acme.dev", "")
	if err != nil || out.Attempt == "" {
		t.Fatalf("a disabled account's request: %+v %v", out, err)
	}
	if n := len(e.SigninMail.Sent()); n != sent {
		t.Fatalf("%d emails sent to a disabled account", n-sent)
	}
	must(t, e.Accounts.Suspend(ctx, ownerID, mai, account.SuspendInput{Suspended: false}))
	if _, err := e.Signin.EmailLink(ctx, access.Client{Binding: "b"}, "mai@acme.dev", ""); err != nil {
		t.Fatal(err)
	}
	if n := len(e.SigninMail.Sent()); n != sent+1 {
		t.Fatalf("enabled again: %d emails", n-sent)
	}
}

// Over the address's allowance, the wait is what is left of its window,
// not the whole window (QA F14).
func TestEmailAllowanceSaysTheTimeLeft(t *testing.T) {
	e := codeEnv(t)
	for range 3 {
		e.ask(t, browser())
	}
	e.Clock.Advance(4 * time.Minute)
	_, err := e.sg.EmailLink(ctx, browser(), codeAddr, "")
	wantRetryAfter(t, err, 6*time.Minute)
}
