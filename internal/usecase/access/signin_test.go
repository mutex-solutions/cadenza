package access_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/softauthn"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func TestPasskeyAddAndSignIn(t *testing.T) {
	e := newSigninEnv(t)
	if me, _ := e.sg.Me(ctx, e.owner); !me.NeedsPasskey {
		t.Fatal("an owner without a passkey is asked to add one")
	}
	added := e.addPasskey(t)
	if len(added.RecoveryCodes) != 10 || added.Passkey.Name != "Laptop" {
		t.Fatalf("the first passkey comes with 10 recovery codes: %+v", added)
	}
	e.dev = softauthn.New() // a second device
	if again := e.addPasskey(t); len(again.RecoveryCodes) != 0 {
		t.Fatal("only the first passkey comes with recovery codes")
	}
	g, err := e.passkeyLogin(t, browser())
	if err != nil || g.NeedsPasskey || g.Device.Method != spec.MethodPasskey || g.Device.Name != "Firefox on Linux" {
		t.Fatalf("passkey sign-in: %+v %v", g, err)
	}
	p := e.auth(t, g.Token)
	if p.Role != accessdomain.RoleOwner || p.Owner != e.owner.Owner || p.DeviceID != g.Device.ID {
		t.Fatalf("principal = %+v", p)
	}
	if k := e.logKinds(t); !slices.Contains(k, spec.LogSignin) || !slices.Contains(k, spec.LogPasskeyAdded) {
		t.Fatalf("security log = %v", k)
	}
}

func TestPasskeyRefusals(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	if _, err := e.passkeyLogin(t, browser()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.passkeyLogin(t, browser(), softauthn.WithCounter(0)); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a counter that went back (a cloned passkey) must be refused: %v", err)
	}
	if _, err := e.passkeyLogin(t, browser(), softauthn.WithChallenge([]byte("another challenge"))); err == nil {
		t.Fatal("an answer to another challenge must be refused")
	}
	start, _ := e.sg.PasskeyLoginStart(ctx)
	resp, _ := e.dev.Get(start.Options, origin)
	in := spec.CeremonyInput{CeremonyID: start.CeremonyID, Response: resp}
	if _, err := e.sg.PasskeyLoginFinish(ctx, browser(), in); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sg.PasskeyLoginFinish(ctx, browser(), in); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a ceremony works once: %v", err)
	}
	if k := e.logKinds(t); !slices.Contains(k, spec.LogSigninFailed) {
		t.Fatalf("failures are logged: %v", k)
	}
}

func TestFailuresSlowDownAnAccount(t *testing.T) {
	e := newSigninEnv(t)
	for range 5 {
		_, _, err := e.sg.PasswordLogin(ctx, browser(), "wrong horse battery")
		wantKind(t, err, kernel.KindUnauthorized)
	}
	_, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	wantKind(t, err, kernel.KindForbidden)
	e.Clock.Advance(10 * time.Minute)
	if _, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery"); err != nil {
		t.Fatalf("the limit ends after its window: %v", err)
	}
}

func TestUpgradedPasswordUntilAPasskey(t *testing.T) {
	e := newSigninEnv(t)
	m, _ := e.sg.Methods(ctx)
	if !m.Password || !m.Passkey {
		t.Fatalf("an upgraded server offers its password and passkeys: %+v", m)
	}
	g, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	if err != nil || !g.NeedsPasskey {
		t.Fatalf("password alone works until a passkey exists, with the banner: %+v %v", g, err)
	}
	e.addPasskey(t)
	_, _, err = e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	wantKind(t, err, kernel.KindForbidden)
	if m, _ := e.sg.Methods(ctx); m.Password {
		t.Fatal("once a passkey exists the password is off")
	}
	_, err = e.sg.SetSettings(ctx, e.owner, spec.SigninSettings{Passkey: true, EmailLink: true, Password: true})
	if err != nil {
		t.Fatal(err)
	}
	_, out, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	if err != nil || out.SecondFactor != spec.MethodPasskey || out.Token != "" {
		t.Fatalf("with passwords on, a password needs the passkey too: %+v %v", out, err)
	}
}

func TestRecoveryCodes(t *testing.T) {
	e := newSigninEnv(t)
	codes := e.addPasskey(t).RecoveryCodes
	typed := strings.ToUpper(strings.ReplaceAll(codes[3], "-", " "))
	g, err := e.sg.RecoverySignin(ctx, browser(), typed)
	if err != nil || !g.NeedsPasskey || g.Device.Method != spec.MethodRecovery {
		t.Fatalf("recovery sign-in: %+v %v", g, err)
	}
	_, err = e.sg.RecoverySignin(ctx, browser(), codes[3])
	wantKind(t, err, kernel.KindUnauthorized)
	fresh, err := e.sg.NewRecoveryCodes(ctx, e.owner.Owner)
	if err != nil || len(fresh.Codes) != 10 {
		t.Fatal(err)
	}
	_, err = e.sg.RecoverySignin(ctx, browser(), codes[4])
	wantKind(t, err, kernel.KindUnauthorized)
}

func TestEmailLink(t *testing.T) {
	e := newSigninEnv(t)
	if err := e.sg.EmailLink(ctx, browser(), "nobody@example.com"); err != nil {
		t.Fatalf("an unknown address gets the same answer: %v", err)
	}
	if len(e.SigninMail.Sent()) != 0 {
		t.Fatal("nothing is sent to an address without an account")
	}
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "Long@Example.com"); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.EmailLink(ctx, browser(), "long@example.com"); err != nil {
		t.Fatal(err)
	}
	tok := linkToken(t, e.SigninMail)
	other := browser()
	other.Binding = "another browser"
	_, err := e.sg.EmailLinkFinish(ctx, other, tok)
	wantKind(t, err, kernel.KindUnauthorized)

	_ = e.sg.EmailLink(ctx, browser(), "long@example.com")
	tok = linkToken(t, e.SigninMail)
	g, err := e.sg.EmailLinkFinish(ctx, browser(), tok)
	if err != nil || g.Device.Method != spec.MethodEmail {
		t.Fatalf("email link sign-in: %+v %v", g, err)
	}
	_, err = e.sg.EmailLinkFinish(ctx, browser(), tok)
	wantKind(t, err, kernel.KindUnauthorized)

	_ = e.sg.EmailLink(ctx, browser(), "long@example.com")
	tok = linkToken(t, e.SigninMail)
	e.Clock.Advance(access.EmailLinkTTL)
	_, err = e.sg.EmailLinkFinish(ctx, browser(), tok)
	wantKind(t, err, kernel.KindUnauthorized)
	for range 3 {
		_ = e.sg.EmailLink(ctx, browser(), "long@example.com")
	}
	if n := len(e.SigninMail.Sent()); n != 6 {
		t.Fatalf("at most 3 links per address per 10 minutes, sent %d", n)
	}
}

func TestSigningInReplacesTheBrowsersSession(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	first, err := e.passkeyLogin(t, browser())
	if err != nil {
		t.Fatal(err)
	}
	c := browser()
	c.OldToken = first.Token
	second, err := e.passkeyLogin(t, c)
	if err != nil || second.Token == first.Token {
		t.Fatal(err)
	}
	_, err = e.Access.Authenticate(ctx, first.Token)
	wantKind(t, err, kernel.KindUnauthorized)
}

func TestDevicesAndSignOut(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	phone := access.Client{IP: "198.51.100.2", UserAgent: "Mozilla/5.0 (Linux; Android 16) Chrome/140.0 Mobile"}
	g, _ := e.passkeyLogin(t, phone)
	list, err := e.sg.Devices(ctx, e.owner)
	if err != nil || len(list.Devices) != 2 {
		t.Fatalf("devices = %+v %v", list, err)
	}
	var current int
	for _, d := range list.Devices {
		if d.Current {
			current++
		}
	}
	if current != 1 {
		t.Fatal("exactly one device is this one")
	}
	if err := e.sg.EndDevice(ctx, &accessdomain.Principal{Owner: "o_someone"}, g.Device.ID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("another account can't sign my device out: %v", err)
	}
	if err := e.sg.EndOtherDevices(ctx, e.owner); err != nil {
		t.Fatal(err)
	}
	_, err = e.Access.Authenticate(ctx, g.Token)
	wantKind(t, err, kernel.KindUnauthorized)
	if list, _ := e.sg.Devices(ctx, e.owner); len(list.Devices) != 1 {
		t.Fatalf("after signing out everywhere else: %+v", list)
	}
}

func TestSettingsChecks(t *testing.T) {
	e := newSigninEnv(t)
	_, err := e.sg.SetSettings(ctx, e.owner, spec.SigninSettings{})
	wantKind(t, err, kernel.KindInvalid)
	bad := spec.SigninSettings{Passkey: true, SSO: &spec.SSOSettings{On: true, Issuer: "http://id.example.com", ClientID: "c", ClientSecret: "s"}}
	_, err = e.sg.SetSettings(ctx, e.owner, bad)
	wantKind(t, err, kernel.KindInvalid)
	good := bad
	good.SSO = &spec.SSOSettings{On: true, Name: "Acme SSO", Issuer: "https://id.example.com/", ClientID: "c", ClientSecret: "s",
		Domains: []string{"@Acme.dev"}, Only: true}
	out, err := e.sg.SetSettings(ctx, e.owner, good)
	if err != nil || out.SSO.ClientSecret != "" || out.SSO.Issuer != "https://id.example.com" || out.SSO.Domains[0] != "acme.dev" {
		t.Fatalf("saved settings = %+v %v", out.SSO, err)
	}
	m, _ := e.sg.Methods(ctx)
	if !m.SSOOnly || m.Passkey || m.EmailLink || m.SSO.Name != "Acme SSO" {
		t.Fatalf("SSO only shows only SSO: %+v", m)
	}
	good.SSO.ClientSecret = ""
	if _, err := e.sg.SetSettings(ctx, e.owner, good); err != nil {
		t.Fatalf("an empty secret keeps the stored one: %v", err)
	}
}
