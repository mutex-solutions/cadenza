package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func TestSetEmailLeavesAddressPendingUntilVerified(t *testing.T) {
	e := newSigninEnv(t)
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "Long@Example.com"))
	mail := e.SigninMail.Sent()
	if len(mail) != 1 || mail[0].To != "long@example.com" || mail[0].Subject != "Verify your email for Cadenza" {
		t.Fatalf("verification mail = %+v", mail)
	}
	wantMe(t, e, "", "long@example.com")
	must(t, emailLink(e.sg, browser(), "long@example.com"))
	if len(e.SigninMail.Sent()) != 1 {
		t.Fatal("a pending address must not get sign-in links")
	}
	if _, err := e.Store.Access().AccountByEmail(ctx, "long@example.com"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a pending address must not identify the account: %v", err)
	}
	tok := verifyToken(t, e.SigninMail)
	must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, tok))
	wantKind(t, e.sg.VerifyEmail(ctx, e.owner.Owner, tok), kernel.KindUnauthorized)
	wantMe(t, e, "long@example.com", "")
	acct, err := e.Store.Access().AccountByEmail(ctx, "long@example.com")
	must(t, err)
	if acct.ID != e.owner.Owner {
		t.Fatalf("verified account by email = %+v", acct)
	}
}

func TestEmailLinkSignsInAfterVerification(t *testing.T) {
	e := newSigninEnv(t)
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "long@example.com"))
	must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)))
	must(t, emailLink(e.sg, browser(), "long@example.com"))
	g, err := e.sg.EmailLinkFinish(ctx, browser(), linkToken(t, e.SigninMail))
	must(t, err)
	if g.Device.Account != e.owner.Owner {
		t.Fatalf("email link after verification = %+v", g)
	}
}

// A pending change keeps the old verified address active, and an outstanding
// sign-in link for an address that was replaced stops working.
func TestPendingEmailKeepsOldVerifiedAddress(t *testing.T) {
	e := newSigninEnv(t)
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "old@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)); err != nil {
		t.Fatal(err)
	}
	if err := emailLink(e.sg, browser(), "old@example.com"); err != nil {
		t.Fatal(err)
	}
	oldLink := linkToken(t, e.SigninMail)
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "new@example.com"); err != nil {
		t.Fatal(err)
	}
	me, err := e.sg.Me(ctx, e.owner)
	if err != nil || me.Email != "old@example.com" || me.PendingEmail != "new@example.com" {
		t.Fatalf("me while pending = %+v %v", me, err)
	}
	before := len(e.SigninMail.Sent())
	if err := emailLink(e.sg, browser(), "new@example.com"); err != nil {
		t.Fatal(err)
	}
	if len(e.SigninMail.Sent()) != before {
		t.Fatal("the pending address must not get sign-in links yet")
	}
	oldStillSignsIn(t, e, oldLink)
	if err := emailLink(e.sg, browser(), "old@example.com"); err != nil {
		t.Fatal(err)
	}
	oldLink = linkToken(t, e.SigninMail)
	if err := e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)); err != nil {
		t.Fatal(err)
	}
	_, err = e.sg.EmailLinkFinish(ctx, browser(), oldLink)
	wantKind(t, err, kernel.KindUnauthorized)
	if _, err := e.Store.Access().AccountByEmail(ctx, "old@example.com"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the replaced address must stop identifying the account: %v", err)
	}
}

// oldStillSignsIn checks the old verified address still signs in while a
// new one is pending, and that a newer email ends the older link.
func oldStillSignsIn(t *testing.T, e *signinEnv, oldLink string) {
	t.Helper()
	if err := emailLink(e.sg, browser(), "old@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sg.EmailLinkFinish(ctx, browser(), oldLink); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a newer email must end the older link: %v", err)
	}
	if _, err := e.sg.EmailLinkFinish(ctx, browser(), linkToken(t, e.SigninMail)); err != nil {
		t.Fatalf("the old verified address still signs in while pending: %v", err)
	}
}

// A squatter's pending claim on an address gets no sign-in link for it, so
// the real owner's email-link sign-in can never land in the squatter's account.
func TestEmailLinkDoesNotMatchPendingAddress(t *testing.T) {
	e := newSigninEnv(t)
	other := &access.Account{ID: "o_squat", Role: access.AccountMember, CreatedAt: e.Clock.Now()}
	if err := e.Store.Access().CreateSigninAccount(ctx, other); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.SetEmail(ctx, other.ID, "victim@acme.dev"); err != nil {
		t.Fatal(err)
	}
	before := len(e.SigninMail.Sent())
	if err := emailLink(e.sg, browser(), "victim@acme.dev"); err != nil {
		t.Fatal(err)
	}
	if len(e.SigninMail.Sent()) != before {
		t.Fatal("a pending address must not get a sign-in link")
	}
	if _, err := e.Store.Access().AccountByEmail(ctx, "victim@acme.dev"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a pending address must not identify the squatter: %v", err)
	}
}

func TestEmailVerificationConflictsWithVerifiedAddress(t *testing.T) {
	e := newSigninEnv(t)
	other := &access.Account{ID: "o_other", Role: access.AccountMember, CreatedAt: e.Clock.Now()}
	if err := e.Store.Access().CreateSigninAccount(ctx, other); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "shared@acme.dev"); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)); err != nil {
		t.Fatal(err)
	}
	wantKind(t, e.sg.SetEmail(ctx, other.ID, "shared@acme.dev"), kernel.KindConflict)

	// The race: both accounts have the same pending address; the first
	// verification wins and the second is a Conflict.
	if err := e.sg.SetEmail(ctx, other.ID, "race@acme.dev"); err != nil {
		t.Fatal(err)
	}
	otherToken := verifyToken(t, e.SigninMail)
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "race@acme.dev"); err != nil {
		t.Fatal(err)
	}
	ownerToken := verifyToken(t, e.SigninMail)
	if err := e.sg.VerifyEmail(ctx, e.owner.Owner, ownerToken); err != nil {
		t.Fatal(err)
	}
	wantKind(t, e.sg.VerifyEmail(ctx, other.ID, otherToken), kernel.KindConflict)
}

func TestVerificationTokenIsSingleUseExpiringAndBoundToAddress(t *testing.T) {
	e := newSigninEnv(t)
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "first@acme.dev"); err != nil {
		t.Fatal(err)
	}
	expired := verifyToken(t, e.SigninMail)
	e.Clock.Advance(access.EmailVerifyTTL)
	wantKind(t, e.sg.VerifyEmail(ctx, e.owner.Owner, expired), kernel.KindUnauthorized)
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "second@acme.dev"); err != nil {
		t.Fatal(err)
	}
	stale := verifyToken(t, e.SigninMail)
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "third@acme.dev"); err != nil {
		t.Fatal(err)
	}
	wantKind(t, e.sg.VerifyEmail(ctx, e.owner.Owner, stale), kernel.KindUnauthorized)
	if err := e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)); err != nil {
		t.Fatal(err)
	}
}

func TestEmailVerificationResend(t *testing.T) {
	e := newSigninEnv(t)
	wantKind(t, e.sg.ResendVerification(ctx, e.owner.Owner), kernel.KindInvalid)
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "resend@acme.dev"); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.ResendVerification(ctx, e.owner.Owner); err != nil {
		t.Fatal(err)
	}
	sent := e.SigninMail.Sent()
	if len(sent) != 2 || sent[1].To != "resend@acme.dev" {
		t.Fatalf("resend mail = %+v", sent)
	}
	if err := e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)); err != nil {
		t.Fatal(err)
	}
	wantKind(t, e.sg.ResendVerification(ctx, e.owner.Owner), kernel.KindInvalid)
}

// Cancelling a change sends no email, so it still works once the account has used up its verification emails.
func TestEmailChangeCancelsAfterTheEmailLimit(t *testing.T) {
	e := newSigninEnv(t)
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "old@acme.dev"))
	must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)))
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "new@acme.dev"))
	must(t, e.sg.ResendVerification(ctx, e.owner.Owner))
	wantKind(t, e.sg.ResendVerification(ctx, e.owner.Owner), kernel.KindRateLimited)
	wantKind(t, e.sg.SetEmail(ctx, e.owner.Owner, "other@acme.dev"), kernel.KindRateLimited)
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "old@acme.dev"))
	wantMe(t, e, "old@acme.dev", "")
}

// A colleague who opens a verification email sent for someone else's account
// cannot verify the address on that account, even while signed in themselves.
func TestVerificationNeedsTheAccountsSession(t *testing.T) {
	e := newSigninEnv(t)
	other := &access.Account{ID: "o_other", Role: access.AccountMember, CreatedAt: e.Clock.Now()}
	if err := e.Store.Access().CreateSigninAccount(ctx, other); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "colleague@acme.dev"); err != nil {
		t.Fatal(err)
	}
	tok := verifyToken(t, e.SigninMail)
	wantKind(t, e.sg.VerifyEmail(ctx, other.ID, tok), kernel.KindForbidden)
	if me, _ := e.sg.Me(ctx, e.owner); me.PendingEmail != "colleague@acme.dev" || me.Email != "" {
		t.Fatalf("a refused verification must not verify the address: %+v", me)
	}
	wantKind(t, e.sg.VerifyEmail(ctx, "", tok), kernel.KindForbidden)
	// Refusals roll back: the same token still works when the right account
	// opens it.
	must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, tok))
	me, err := e.sg.Me(ctx, e.owner)
	must(t, err)
	if me.Email != "colleague@acme.dev" || me.PendingEmail != "" {
		t.Fatalf("the right account's verification did not apply: %+v", me)
	}
}
