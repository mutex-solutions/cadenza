package access_test

import (
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// claimEnvFrom is e's store with another configured owner address, as
// after the operator changed CADENZA_OWNER_EMAIL and restarted.
func claimEnvFrom(t *testing.T, e *testkit.Env) (*testkit.Env, *access.Signin) {
	t.Helper()
	return e, access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail,
		BaseURL: e.BaseURL, Gate: e.Accounts, Invites: e.Accounts, OwnerEmail: "new-owner@example.com"})
}

// The owner address's first emailed code makes it the owner, whatever case
// it was typed in; the code then works like any sign-in.
func TestFirstSignInClaimsTheOwner(t *testing.T) {
	e, sg := ownerEmailEnv(t, nil)
	s, err := sg.EmailLink(ctx, browser(), " OWNER@example.com ", "")
	must(t, err)
	g, err := sg.EmailCodeSignin(ctx, browser(), s.Attempt, mailCode(t, e.SigninMail))
	if err != nil || !g.NewOwner || !g.NeedsPasskey || g.Device.Method != access.MethodEmail {
		t.Fatalf("first sign-in: %+v, %v", g, err)
	}
	o, err := e.Store.Access().GetOwner(ctx)
	if err != nil || o.PasswordHash != "" || !o.EmailSetup || g.Device.Account != o.ID {
		t.Fatalf("owner = %+v, %v", o, err)
	}
	if open, _ := sg.OwnerUnclaimed(ctx); open {
		t.Fatal("still unclaimed")
	}
	// The link works the same, and a later sign-in makes nothing new.
	must(t, emailLink(sg, browser(), ownerAddr))
	g, err = sg.EmailLinkFinish(ctx, browser(), mailToken(t, e.SigninMail, access.EmailLinkPath))
	if err != nil || g.NewOwner || g.Device.Account != o.ID {
		t.Fatalf("later sign-in: %+v, %v", g, err)
	}
}

// Only the configured address can claim: another address, one that looks
// like it, or a claim begun before the setting changed gets no owner.
func TestOnlyTheOwnerAddressClaims(t *testing.T) {
	e, sg := ownerEmailEnv(t, nil)
	for _, addr := range []string{"intruder@example.org", "owner@example.com.evil.test", "оwner@example.com"} { // the last one starts with a Cyrillic о
		s, err := sg.EmailLink(ctx, browser(), addr, "")
		if err != nil && !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%s: %v", addr, err)
		}
		if len(e.SigninMail.Sent()) != 0 {
			t.Fatalf("%s got an email", addr)
		}
		if err == nil {
			_, err = sg.EmailCodeSignin(ctx, browser(), s.Attempt, "123456")
			wantKind(t, err, kernel.KindUnauthorized)
		}
	}
	if open, _ := sg.OwnerUnclaimed(ctx); !open {
		t.Fatal("someone claimed the server")
	}

	must(t, emailLink(sg, browser(), ownerAddr))
	_, other := claimEnvFrom(t, e)
	token := mailToken(t, e.SigninMail, access.EmailLinkPath)
	_, err := other.EmailLinkFinish(ctx, browser(), token)
	wantKind(t, err, kernel.KindUnauthorized)
	if _, err := e.Store.Access().GetOwner(ctx); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("an old claim made an owner: %v", err)
	}
	_, err = sg.EmailLinkFinish(ctx, browser(), token)
	must(t, err)
}

// Two first sign-ins at once (two browsers) end in one owner, both signed in.
func TestClaimRace(t *testing.T) {
	e, sg := ownerEmailEnv(t, nil)
	a, b := browser(), browser()
	b.Binding = "cookie-2"
	sa, err := sg.EmailLink(ctx, a, ownerAddr, "")
	must(t, err)
	codeA := mailCode(t, e.SigninMail)
	sb, err := sg.EmailLink(ctx, b, ownerAddr, "")
	must(t, err)
	codeB := mailCode(t, e.SigninMail)
	var wg sync.WaitGroup
	grants := make([]access.Grant, 2)
	errs := make([]error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); grants[0], errs[0] = sg.EmailCodeSignin(ctx, a, sa.Attempt, codeA) }()
	go func() { defer wg.Done(); grants[1], errs[1] = sg.EmailCodeSignin(ctx, b, sb.Attempt, codeB) }()
	wg.Wait()
	must(t, errs[0])
	must(t, errs[1])
	if grants[0].Device.Account != grants[1].Device.Account || grants[0].NewOwner == grants[1].NewOwner {
		t.Fatalf("grants: %+v / %+v", grants[0], grants[1])
	}
}

// A server that has an owner with another address can't be claimed, and in
// Local mode the address keeps first-run setup by email instead.
func TestNoClaimOnceOwnedOrInLocalMode(t *testing.T) {
	e, sg := ownerEmailEnv(t, nil)
	must(t, e.Access.Setup(ctx, "correct horse battery"))
	if open, _ := sg.OwnerUnclaimed(ctx); open {
		t.Fatal("an owned server is unclaimed")
	}
	must(t, emailLink(sg, browser(), ownerAddr))
	if len(e.SigninMail.Sent()) != 0 {
		t.Fatal("the owner address got an email from a server it doesn't own")
	}
	_, local := ownerEmailEnv(t, localMode)
	if local.ClaimByEmail() || !local.SetupByEmail() {
		t.Fatal("Local mode keeps setup by email")
	}
	if open, _ := local.OwnerUnclaimed(ctx); open {
		t.Fatal("Local mode is never unclaimed")
	}
}
