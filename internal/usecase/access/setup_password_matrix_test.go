package access_test

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/testkit/softauthn"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// emailOwnerEnv is a server set up by email, with passkeys, its owner
// signed in on one browser and then given a password on the server's
// command line (`cadenza-server owner reset-password`).
func emailOwnerEnv(t *testing.T) *signinEnv {
	t.Helper()
	e := testkit.New(t)
	pk, err := webauthn.New(webauthn.Config{RPID: "cadenza.test", RPName: "Cadenza", Origins: []string{origin}})
	if err != nil {
		t.Fatal(err)
	}
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Passkeys: pk, Mailer: e.SigninMail,
		BaseURL: origin, Gate: e.Accounts, Invites: e.Accounts, OwnerEmail: ownerAddr})
	se := &signinEnv{Env: e, sg: sg, sso: &fakeSSO{}, dev: softauthn.New()}
	must(t, e.Access.SetupOwner(ctx, ownerAddr))
	g, _, err := sg.SetupSession(ctx, browser())
	must(t, err)
	must(t, e.Access.ResetPassword(ctx, "correct horse battery"))
	// The reset ended the setup session. Sign in again as the email owner.
	token, err := e.SignIn(g.Device.Account)
	must(t, err)
	se.owner = se.auth(t, token)
	return se
}

// A password set on the command line for an owner made by email setup
// never signs in alone: not while passwords are off, not while it has no
// passkey, and with a passkey only as the first of two steps. The sign-in
// page offers it only when passwords are on and a passkey can be the second step.
func TestEmailOwnerPasswordFollowsTheSettings(t *testing.T) {
	e := emailOwnerEnv(t)
	o, err := e.Store.Access().GetOwner(ctx)
	if err != nil || !o.EmailSetup || o.PasswordHash == "" {
		t.Fatalf("owner = %+v, %v", o, err)
	}
	login := func() (access.SigninOutput, error) {
		g, out, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
		if g.Token != "" {
			t.Fatal("the password alone signed in")
		}
		return out, err
	}
	methods := func() bool {
		m, err := e.sg.Methods(ctx, browser())
		must(t, err)
		return m.Password
	}
	if methods() {
		t.Fatal("passwords off: the page offers a password")
	}
	_, err = login()
	wantKind(t, err, kernel.KindForbidden)

	st, err := e.sg.Settings(ctx)
	must(t, err)
	st.Password = true
	_, err = e.sg.SetSettings(ctx, e.owner, st)
	must(t, err)
	if methods() {
		t.Fatal("passwords on but no passkey for the second step: the page offers a password that can't work")
	}
	_, err = login()
	wantKind(t, err, kernel.KindForbidden) // no passkey for the second step

	e.addPasskey(t)
	if !methods() {
		t.Fatal("passwords on, with a passkey: the page offers no password")
	}
	out, err := login()
	if err != nil || out.SecondFactor != access.MethodPasskey {
		t.Fatalf("with a passkey: %+v %v", out, err)
	}

	st.Password = false
	_, err = e.sg.SetSettings(ctx, e.owner, st)
	must(t, err)
	_, err = login()
	wantKind(t, err, kernel.KindForbidden)
}

// An owner made with a password (the setup token, or v0.1) keeps the
// password alone until it adds a passkey, whatever the settings: that is
// how such a server is signed in to at all.
func TestPasswordOwnerKeepsThePasswordUntilAPasskey(t *testing.T) {
	e := newSigninEnv(t)
	if m, err := e.sg.Methods(ctx, browser()); err != nil || !m.Password {
		t.Fatalf("methods = %+v %v", m, err)
	}
	if g, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery"); err != nil || g.Token == "" {
		t.Fatalf("password alone: %v", err)
	}
	e.addPasskey(t)
	_, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	wantKind(t, err, kernel.KindForbidden)
}

// With passwords on and passkeys off, the passkey step after the password is
// refused, so the sign-in page offers no password to an owner with a passkey.
func TestPasswordIsNotOfferedWithoutItsPasskeyStep(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	offered := func(passkeys bool) bool {
		t.Helper()
		// Stored, not switched: this owner has no other way in, so an admin can't switch passkeys off any more.
		must(t, e.Store.Access().SaveSigninSettings(ctx, fmt.Appendf(nil, `{"password":true,"passkey":%t}`, passkeys), e.Clock.Now()))
		m, err := e.sg.Methods(ctx, browser())
		must(t, err)
		return m.Password
	}
	if !offered(true) {
		t.Fatal("passwords and passkeys on: the page offers no password")
	}
	if offered(false) {
		t.Fatal("passkeys off: the page offers a password that is always refused")
	}
	_, err := e.passkeyLogin(t, browser())
	wantKind(t, err, kernel.KindUnauthorized)
}
