package access_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const ownerAddr = "owner@example.com"

// ownerSetupEnv is a fresh server locked to ownerAddr.
func ownerSetupEnv(t *testing.T) (*testkit.Env, *access.Signin) {
	t.Helper()
	return ownerEmailEnv(t, localMode)
}

// ownerEmailEnv is a server with CADENZA_OWNER_EMAIL, in Local mode when
// local says so, and in Public mode when local is nil.
func ownerEmailEnv(t *testing.T, local func() bool) (*testkit.Env, *access.Signin) {
	t.Helper()
	e := testkit.New(t)
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail,
		BaseURL: e.BaseURL, Gate: e.Accounts, Invites: e.Accounts, OwnerEmail: ownerAddr, Local: local})
	return e, sg
}

// The configured address gets a link; opening it in the same browser makes
// that address the owner, verified.
func TestSetupByEmailMakesTheConfiguredOwner(t *testing.T) {
	e, sg := ownerSetupEnv(t)
	if !sg.SetupByEmail() {
		t.Fatal("setup is not by email")
	}
	if err := setupLink(sg, browser(), "  Owner@Example.COM "); err != nil {
		t.Fatal(err)
	}
	sent := e.SigninMail.Sent()
	if len(sent) != 1 || sent[0].To != ownerAddr || !strings.Contains(sent[0].Text, e.BaseURL+access.SetupEmailPath+"#token=") {
		t.Fatalf("sent %+v", sent)
	}
	email, err := sg.TakeSetupEmail(ctx, browser(), mailToken(t, e.SigninMail, access.SetupEmailPath))
	if err != nil || email != ownerAddr {
		t.Fatalf("take = %q, %v", email, err)
	}
	if err := e.Access.SetupOwner(ctx, email); err != nil {
		t.Fatal(err)
	}
	ownerHasAddress(t, e, sg)
	if other, err := sg.OwnerEmailDiffers(ctx); err != nil || other != "" {
		t.Fatalf("differs = %q, %v", other, err)
	}
	if err := setupLink(sg, browser(), ownerAddr); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a link after setup: %v", err)
	}
}

// ownerHasAddress signs the setup browser in and checks the owner's verified
// address is ownerAddr.
func ownerHasAddress(t *testing.T, e *testkit.Env, sg *access.Signin) {
	t.Helper()
	g, _, err := sg.SetupSession(ctx, browser())
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.Access.Authenticate(ctx, g.Token)
	if err != nil {
		t.Fatal(err)
	}
	me, err := sg.Me(ctx, p)
	if err != nil || me.Email != ownerAddr || me.PendingEmail != "" {
		t.Fatalf("owner = %+v, %v", me, err)
	}
}

// Any other address gets the same answer as the configured one, so the
// answer never names or confirms it; no email goes out, and no code works
// for that attempt.
func TestSetupByEmailRefusesOtherAddresses(t *testing.T) {
	e, sg := ownerSetupEnv(t)
	other, err := sg.SetupEmailLink(ctx, browser(), "someone@example.com")
	if err != nil || other.Attempt == "" {
		t.Fatalf("other address: %+v, %v", other, err)
	}
	if n := len(e.SigninMail.Sent()); n != 0 {
		t.Fatalf("sent %d emails", n)
	}
	owner, err := sg.SetupEmailLink(ctx, browser(), ownerAddr)
	if err != nil || owner.Expires != other.Expires || owner.ResendIn != other.ResendIn || len(owner.Attempt) != len(other.Attempt) {
		t.Fatalf("the answers differ: %+v and %+v, %v", owner, other, err)
	}
	for _, code := range []string{mailCode(t, e.SigninMail), "000000"} {
		if _, err := sg.TakeSetupCode(ctx, browser(), other.Attempt, code); !kernel.Is(err, kernel.KindUnauthorized) {
			t.Fatalf("code %s for the other address: %v", code, err)
		}
	}
	if err := setupLink(sg, browser(), "not an address"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("bad address: %v", err)
	}
}

// The link works once, only in the browser that asked, for 10 minutes.
func TestSetupLinkIsSingleUseBoundAndShortLived(t *testing.T) {
	e, sg := ownerSetupEnv(t)
	send := func() string {
		t.Helper()
		e.Clock.Advance(11 * time.Minute) // a new window for the per-address limit
		if err := setupLink(sg, browser(), ownerAddr); err != nil {
			t.Fatal(err)
		}
		return mailToken(t, e.SigninMail, access.SetupEmailPath)
	}
	token := send()
	other := browser()
	other.Binding = "cookie-2"
	if _, err := sg.TakeSetupEmail(ctx, other, token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("another browser: %v", err)
	}
	token = send()
	if _, err := sg.TakeSetupEmail(ctx, browser(), token); err != nil {
		t.Fatal(err)
	}
	if _, err := sg.TakeSetupEmail(ctx, browser(), token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("replayed link: %v", err)
	}
	token = send()
	e.Clock.Advance(access.EmailLinkTTL)
	if _, err := sg.TakeSetupEmail(ctx, browser(), token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("expired link: %v", err)
	}
	if _, err := sg.TakeSetupEmail(ctx, browser(), ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("no link: %v", err)
	}
}

// Links to the configured address are limited, so the setup page cannot be
// used to flood the owner's inbox.
func TestSetupLinksAreLimited(t *testing.T) {
	e, sg := ownerSetupEnv(t)
	for range 3 {
		if err := setupLink(sg, browser(), ownerAddr); err != nil {
			t.Fatal(err)
		}
	}
	if err := setupLink(sg, browser(), ownerAddr); !kernel.Is(err, kernel.KindRateLimited) {
		t.Fatalf("fourth link: %v", err)
	}
	if n := len(e.SigninMail.Sent()); n != 3 {
		t.Fatalf("sent %d", n)
	}
}

// A link is refused without email, without a browser cookie, and on a
// server that keeps the setup token.
func TestSetupLinkNeedsEmailACookieAndTheSetting(t *testing.T) {
	e, sg := ownerSetupEnv(t)
	noCookie := browser()
	noCookie.Binding = ""
	if err := setupLink(sg, noCookie, ownerAddr); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("no cookie: %v", err)
	}
	e.SigninMail.Off = true
	if err := setupLink(sg, browser(), ownerAddr); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("no email: %v", err)
	}
	if e.Signin.SetupByEmail() {
		t.Fatal("a server without the setting sets up by email")
	}
	if err := setupLink(e.Signin, browser(), ownerAddr); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("token server: %v", err)
	}
	if _, err := e.Signin.TakeSetupEmail(ctx, browser(), "x"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("token server take: %v", err)
	}
}

// Once an owner exists the setting has no effect; the server can say so
// when the owner's address differs.
func TestOwnerEmailDiffersFromAnExistingOwner(t *testing.T) {
	e, sg := ownerSetupEnv(t)
	if other, err := sg.OwnerEmailDiffers(ctx); err != nil || other != "" {
		t.Fatalf("before setup: %q, %v", other, err)
	}
	if err := e.Access.Setup(ctx, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if other, err := sg.OwnerEmailDiffers(ctx); err != nil || other != "(none)" {
		t.Fatalf("owner without an address: %q, %v", other, err)
	}
	if other, err := e.Signin.OwnerEmailDiffers(ctx); err != nil || other != "" {
		t.Fatalf("without the setting: %q, %v", other, err)
	}
}

// localMode is a Local-mode server: there CADENZA_OWNER_EMAIL keeps first-run
// setup by email. On a Public server the address claims the owner by
// signing in instead (owner_claim_test.go).
func localMode() bool { return true }

// The first owner has a handle kept from the address they set the server up
// with (owner@ is nobody's name), live once they press Continue.
func TestTheFirstOwnerHasAHandleKept(t *testing.T) {
	e, sg := ownerSetupEnv(t)
	if err := setupLink(sg, browser(), ownerAddr); err != nil {
		t.Fatal(err)
	}
	email, err := sg.TakeSetupEmail(ctx, browser(), mailToken(t, e.SigninMail, access.SetupEmailPath))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Access.SetupOwner(ctx, email); err != nil {
		t.Fatal(err)
	}
	g, _, err := sg.SetupSession(ctx, browser())
	if err != nil {
		t.Fatal(err)
	}
	owner := g.Device.Account
	if _, err := e.Accounts.SetMode(ctx, owner, account.ModePublic); err != nil {
		t.Fatal(err)
	}
	p, err := e.Sharing.People(ctx, owner)
	if err != nil || p.Handle != "" || p.Suggested != "example" || !p.AskHandle {
		t.Fatalf("%+v, %v", p.Names, err)
	}
	if p, err = e.Sharing.SetPeople(ctx, owner, sharing.PeopleInput{Handle: &p.Suggested}); err != nil || p.Handle != "example" || p.AskHandle {
		t.Fatalf("after Continue %+v, %v", p.Names, err)
	}
}
