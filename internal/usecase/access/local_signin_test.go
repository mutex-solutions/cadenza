package access_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func TestLocalPasswordWorksOnlyOnTheServersComputer(t *testing.T) {
	e := testkit.New(t)
	if err := e.Access.Setup(ctx, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Local: func() bool { return true }})
	_, _, err := sg.PasswordLogin(ctx, browser(), "correct horse battery")
	wantKind(t, err, kernel.KindForbidden)
	// In the image the program is not on the PATH: only its full path runs.
	if refusal, ok := errors.AsType[*kernel.Error](err); !ok || !strings.Contains(refusal.Fix, "docker compose exec cadenza /cadenza-server device approve <code>") {
		t.Errorf("the fix has no Docker command that works: %v", err)
	}
	here := browser()
	here.Loopback = true
	if _, _, err := sg.PasswordLogin(ctx, here, "correct horse battery"); err != nil {
		t.Fatalf("on the server's own computer the password works: %v", err)
	}
}

// Methods offers the password only to the client PasswordLogin would allow
// to use it: in Local mode, the server's own computer.
func TestLocalMethodsNeverAdvertiseARefusedPassword(t *testing.T) {
	e := testkit.New(t)
	if err := e.Access.Setup(ctx, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Local: func() bool { return true }})
	remote, err := sg.Methods(ctx, browser())
	if err != nil {
		t.Fatal(err)
	}
	if remote.Password {
		t.Fatalf("a remote browser is not offered the refused password: %+v", remote)
	}
	here := browser()
	here.Loopback = true
	local, err := sg.Methods(ctx, here)
	if err != nil {
		t.Fatal(err)
	}
	if !local.Password {
		t.Fatalf("the server's own computer is offered the password: %+v", local)
	}
}

func TestWrongGuessesNeverLockTheOwnerOut(t *testing.T) {
	e := newSigninEnv(t)
	attacker := browser()
	attacker.IP = "198.51.100.66"
	for range 50 {
		_, _, err := e.sg.PasswordLogin(ctx, attacker, "wrong horse battery")
		if !kernel.Is(err, kernel.KindUnauthorized) && !kernel.Is(err, kernel.KindRateLimited) {
			t.Fatal(err)
		}
	}
	if _, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery"); err != nil {
		t.Fatalf("guesses from elsewhere don't lock the owner out: %v", err)
	}
	_, _, err := e.sg.PasswordLogin(ctx, attacker, "correct horse battery")
	wantKind(t, err, kernel.KindRateLimited)
	e.Clock.Advance(10 * time.Minute)
	if _, _, err := e.sg.PasswordLogin(ctx, attacker, "correct horse battery"); err != nil {
		t.Fatalf("the wait is a backoff that ends: %v", err)
	}
}

func TestBackoffGrows(t *testing.T) {
	e := newSigninEnv(t)
	for range 3 {
		_, _, err := e.sg.PasswordLogin(ctx, browser(), "wrong horse battery")
		wantKind(t, err, kernel.KindUnauthorized)
	}
	_, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	wantKind(t, err, kernel.KindRateLimited)
	e.Clock.Advance(time.Second)
	if _, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery"); err != nil {
		t.Fatalf("a second after the third failure: %v", err)
	}
}

func TestSetupNeedsTheTokenFromElsewhere(t *testing.T) {
	e := testkit.New(t)
	err := e.Access.CheckSetup("", false)
	wantKind(t, err, kernel.KindForbidden)
	if err := e.Access.CheckSetup("", true); err != nil {
		t.Fatalf("setup works on the server's own computer: %v", err)
	}
	token := e.Access.NewSetupToken()
	for input, want := range map[string]string{
		"":        "setting up this server needs its setup token",
		"expired": "that setup token is not the current one",
	} {
		err := e.Access.CheckSetup(input, false)
		wantKind(t, err, kernel.KindForbidden)
		if refusal, ok := errors.AsType[*kernel.Error](err); !ok || refusal.Msg != want {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if err := e.Access.CheckSetup(token, false); err != nil {
		t.Fatalf("with the token from the log, setup works from anywhere: %v", err)
	}
	e.Access.EndSetup()
	wantKind(t, e.Access.CheckSetup(token, false), kernel.KindForbidden)
}

// A Local server offers the passkey only once its owner has one; a Public
// server offers it to everyone, since any account may have one.
func TestLocalMethodsOfferAPasskeyOnlyWhenTheOwnerHasOne(t *testing.T) {
	e := newSigninEnv(t)
	pk, err := webauthn.New(webauthn.Config{RPID: "cadenza.test", RPName: "Cadenza", Origins: []string{origin}})
	if err != nil {
		t.Fatal(err)
	}
	local := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Passkeys: pk, Local: func() bool { return true }})
	here := browser()
	here.Loopback = true
	if m, err := local.Methods(ctx, here); err != nil || m.Passkey {
		t.Fatalf("no passkey yet: %+v, %v", m, err)
	}
	if m, err := e.sg.Methods(ctx, browser()); err != nil || !m.Passkey {
		t.Fatalf("Public mode: %+v, %v", m, err)
	}
	e.addPasskey(t)
	if m, err := local.Methods(ctx, here); err != nil || !m.Passkey {
		t.Fatalf("with a passkey: %+v, %v", m, err)
	}
}

// A Local server has only its owner: the sign-in page offers an emailed code
// only when the owner has an address it can go to.
func TestLocalMethodsOfferEmailOnlyWhenTheOwnerHasAnAddress(t *testing.T) {
	e := testkit.New(t)
	must(t, e.Access.Setup(ctx, "correct horse battery"))
	deps := access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail, BaseURL: e.BaseURL}
	if m, err := access.NewSignin(deps).Methods(ctx, browser()); err != nil || !m.EmailLink || !m.EmailCode {
		t.Fatalf("Public mode: %+v, %v", m, err)
	}
	deps.Local = localMode
	if m, err := access.NewSignin(deps).Methods(ctx, browser()); err != nil || m.EmailLink || m.EmailCode {
		t.Fatalf("an owner with a password and no address: %+v, %v", m, err)
	}

	e, sg := ownerSetupEnv(t)
	must(t, e.Access.SetupOwner(ctx, ownerAddr))
	if m, err := sg.Methods(ctx, browser()); err != nil || !m.EmailLink || !m.EmailCode {
		t.Fatalf("an owner set up by email: %+v, %v", m, err)
	}
}
