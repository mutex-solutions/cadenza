package access_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/testkit/softauthn"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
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
	if err != nil || g.NeedsPasskey || g.Device.Method != access.MethodPasskey || g.Device.Name != "Firefox on Linux" {
		t.Fatalf("passkey sign-in: %+v %v", g, err)
	}
	p := e.auth(t, g.Token)
	if p.Role != accessdomain.RoleOwner || p.Owner != e.owner.Owner || p.DeviceID != g.Device.ID {
		t.Fatalf("principal = %+v", p)
	}
	if k := e.logKinds(t); !slices.Contains(k, access.LogSignin) || !slices.Contains(k, access.LogPasskeyAdded) {
		t.Fatalf("security log = %v", k)
	}
}

func TestPasskeyRefusals(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	if _, err := e.passkeyLogin(t, browser()); err != nil {
		t.Fatal(err)
	}
	_, err := e.passkeyLogin(t, browser(), softauthn.WithCounter(0))
	wantSigninMessage(t, err, kernel.KindUnauthorized, "may have been copied", "sign in another way, then remove this passkey")
	_, err = e.passkeyLogin(t, browser(), softauthn.WithChallenge([]byte("another challenge")))
	wantSigninMessage(t, err, kernel.KindUnauthorized, "could not be verified", "sign in another way")
	start, _ := e.sg.PasskeyLoginStart(ctx)
	resp, _ := e.dev.Get(start.Options, origin)
	in := access.CeremonyInput{CeremonyID: start.CeremonyID, Response: resp}
	if _, err := e.sg.PasskeyLoginFinish(ctx, browser(), in); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sg.PasskeyLoginFinish(ctx, browser(), in); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a ceremony works once: %v", err)
	}
	if k := e.logKinds(t); !slices.Contains(k, access.LogSigninFailed) {
		t.Fatalf("failures are logged: %v", k)
	}
}

func TestUpgradedPasswordUntilAPasskey(t *testing.T) {
	e := newSigninEnv(t)
	m, _ := e.sg.Methods(ctx, browser())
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
	if m, _ := e.sg.Methods(ctx, browser()); m.Password {
		t.Fatal("once a passkey exists the password is off")
	}
	_, err = e.sg.SetSettings(ctx, e.owner, access.SigninSettings{Passkey: true, EmailLink: true, Password: true})
	if err != nil {
		t.Fatal(err)
	}
	_, out, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	if err != nil || out.SecondFactor != access.MethodPasskey || out.Token != "" {
		t.Fatalf("with passwords on, a password needs the passkey too: %+v %v", out, err)
	}
}

func TestPasswordSigninNamesTheDevice(t *testing.T) {
	e := newSigninEnv(t)
	app := browser()
	app.UserAgent, app.DeviceName = "okhttp/4.12.0", "  Pixel 9 (Cadenza app) "
	g, _, err := e.sg.PasswordLogin(ctx, app, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if g.Device.Name != "Pixel 9 (Cadenza app)" {
		t.Fatalf("an app is listed by the name it gave, got %q", g.Device.Name)
	}
	g, _, err = e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	if err != nil || g.Device.Name != "Firefox on Linux" {
		t.Fatalf("a browser is named from its User-Agent, got %q %v", g.Device.Name, err)
	}
}

func TestRecoveryCodes(t *testing.T) {
	e := newSigninEnv(t)
	codes := e.addPasskey(t).RecoveryCodes
	typed := strings.ToUpper(strings.ReplaceAll(codes[3], "-", " "))
	g, err := e.sg.RecoverySignin(ctx, browser(), typed)
	if err != nil || !g.NeedsPasskey || g.Device.Method != access.MethodRecovery {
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
	if err := emailLink(e.sg, browser(), "nobody@example.com"); err != nil {
		t.Fatalf("an unknown address gets the same answer: %v", err)
	}
	if len(e.SigninMail.Sent()) != 0 {
		t.Fatal("nothing is sent to an address without an account")
	}
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "Long@Example.com"); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)); err != nil {
		t.Fatal(err)
	}
	if err := emailLink(e.sg, browser(), "long@example.com"); err != nil {
		t.Fatal(err)
	}
	tok := linkToken(t, e.SigninMail)
	other := browser()
	other.Binding = "another browser"
	_, err := e.sg.EmailLinkFinish(ctx, other, tok)
	wantKind(t, err, kernel.KindUnauthorized)

	_ = emailLink(e.sg, browser(), "long@example.com")
	tok = linkToken(t, e.SigninMail)
	g, err := e.sg.EmailLinkFinish(ctx, browser(), tok)
	if err != nil || g.Device.Method != access.MethodEmail {
		t.Fatalf("email link sign-in: %+v %v", g, err)
	}
	_, err = e.sg.EmailLinkFinish(ctx, browser(), tok)
	wantKind(t, err, kernel.KindUnauthorized)

	_ = emailLink(e.sg, browser(), "long@example.com")
	tok = linkToken(t, e.SigninMail)
	e.Clock.Advance(access.EmailLinkTTL)
	_, err = e.sg.EmailLinkFinish(ctx, browser(), tok)
	wantKind(t, err, kernel.KindUnauthorized)
	for range 3 {
		_ = emailLink(e.sg, browser(), "long@example.com")
	}
	if n := len(e.SigninMail.Sent()); n != 7 { // verification and six sign-in links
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
	someone, madeUp := &accessdomain.Principal{Owner: "o_someone"}, kernel.NewID("sd")
	theirs, none := e.sg.EndDevice(ctx, someone, g.Device.ID), e.sg.EndDevice(ctx, someone, madeUp)
	if !kernel.Is(theirs, kernel.KindNotFound) {
		t.Fatalf("another account can't sign my device out: %v", theirs)
	}
	if none == nil || strings.ReplaceAll(none.Error(), madeUp, g.Device.ID) != theirs.Error() {
		t.Fatalf("a device of another account: %v; one that isn't there: %v", theirs, none)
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

// Signing out everywhere else from an app keeps that app signed in: it is
// detached from the browser that handed it the sign-in, and the browser and
// other devices are signed out.
func TestSignOutEverywhereElseFromAnAppKeepsTheApp(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	browserGrant, err := e.passkeyLogin(t, browser())
	if err != nil {
		t.Fatal(err)
	}
	browserPrincipal := e.auth(t, browserGrant.Token)
	verifier := kernel.NewSecret("")
	code, err := e.sg.AppCode(ctx, browserPrincipal, access.AppCodeInput{Challenge: access.PKCEChallenge(verifier), Redirect: "cadenza://signin"})
	if err != nil {
		t.Fatal(err)
	}
	codeURL := code.URL
	_, codeToken, _ := strings.Cut(codeURL, "code=")
	codeToken, _, _ = strings.Cut(codeToken, "&")
	app, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantCode, Code: codeToken, Verifier: verifier, DeviceName: "Phone"})
	if err != nil {
		t.Fatal(err)
	}
	appPrincipal := e.auth(t, app.AccessToken)
	other, err := e.passkeyLogin(t, access.Client{IP: "198.51.100.9", UserAgent: "Mozilla/5.0 (X11; Linux x86_64) Firefox/140.0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.sg.EndOtherDevices(ctx, appPrincipal); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.Authenticate(ctx, app.AccessToken); err != nil {
		t.Fatalf("the app that asked to sign out everywhere else was signed out: %v", err)
	}
	if _, err := e.Access.Authenticate(ctx, browserGrant.Token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("the browser that handed off the app is still signed in: %v", err)
	}
	if _, err := e.Access.Authenticate(ctx, other.Token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("another device is still signed in: %v", err)
	}
}

// The browser an app was signed in from is signed out while the app's own call
// is on its way: the app stays signed out, and the other devices signed in.
func TestSignOutEverywhereElseFromAnAppThatIsSignedOutEndsNobody(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	browserGrant, err := e.passkeyLogin(t, browser())
	if err != nil {
		t.Fatal(err)
	}
	browserPrincipal := e.auth(t, browserGrant.Token)
	verifier := kernel.NewSecret("")
	code, err := e.sg.AppCode(ctx, browserPrincipal, access.AppCodeInput{Challenge: access.PKCEChallenge(verifier), Redirect: "cadenza://signin"})
	if err != nil {
		t.Fatal(err)
	}
	_, codeToken, _ := strings.Cut(code.URL, "code=")
	codeToken, _, _ = strings.Cut(codeToken, "&")
	app, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantCode, Code: codeToken, Verifier: verifier, DeviceName: "Phone"})
	if err != nil {
		t.Fatal(err)
	}
	appPrincipal := e.auth(t, app.AccessToken) // the call has come in
	other, err := e.passkeyLogin(t, access.Client{IP: "198.51.100.9", UserAgent: "Mozilla/5.0 (X11; Linux x86_64) Firefox/140.0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.sg.Signout(ctx, browserGrant.Token); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.EndOtherDevices(ctx, appPrincipal); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Errorf("signing out everywhere else: %v, want signed out", err)
	}
	if _, err := e.Access.Authenticate(ctx, app.AccessToken); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Errorf("the app is signed in again: %v", err)
	}
	if _, err := e.Access.Authenticate(ctx, other.Token); err != nil {
		t.Errorf("the other device was signed out: %v", err)
	}
}

// If an admin turns email links off after an invite link was sent but before
// the emailed link is opened, finishing the link must not create the account
// or close the invite.
func TestInviteSignUpRechecksSettingsBeforeAccepting(t *testing.T) {
	e := testkit.New(t)
	ownerID, ownerToken := e.Public(t)
	inv, err := e.Accounts.Invite(ctx, ownerID, account.InviteInput{Email: "mai@acme.dev"})
	if err != nil {
		t.Fatal(err)
	}
	inviteToken := strings.TrimPrefix(inv.Link, e.BaseURL+account.InvitePath)
	c := access.Client{Binding: "invite-browser"}
	if err := e.Signin.InviteEmailLink(ctx, c, inviteToken); err != nil {
		t.Fatal(err)
	}
	sent := e.SigninMail.Sent()
	if len(sent) != 1 {
		t.Fatalf("invite mails = %d", len(sent))
	}
	stepToken := ""
	for _, field := range strings.Fields(sent[0].Text) {
		u, err := url.Parse(field)
		if err != nil || !strings.HasSuffix(u.Path, access.EmailLinkPath) {
			continue
		}
		q, err := url.ParseQuery(u.Fragment)
		if err != nil {
			t.Fatal(err)
		}
		stepToken = q.Get("token")
	}
	if stepToken == "" {
		t.Fatalf("no step token in %q", sent[0].Text)
	}
	owner, err := e.Access.Authenticate(ctx, ownerToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Signin.SetSettings(ctx, owner, access.SigninSettings{Passkey: true, EmailLink: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Signin.EmailLinkFinish(ctx, c, stepToken); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("email link finish after email sign-in turned off: %v", err)
	}
	if _, err := e.Accounts.ByEmail(ctx, "mai@acme.dev"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the account was created despite email sign-in being off: %v", err)
	}
	if _, err := e.Accounts.CheckInvite(ctx, inviteToken); err != nil {
		t.Fatalf("the invite must stay open: %v", err)
	}
	_, err = e.Signin.SetSettings(ctx, owner, access.SigninSettings{Passkey: true, EmailLink: true})
	must(t, err)
	_, err = e.Signin.EmailLinkFinish(ctx, c, stepToken)
	must(t, err)
}

func TestSettingsChecks(t *testing.T) {
	e := newSigninEnv(t)
	_, err := e.sg.SetSettings(ctx, e.owner, access.SigninSettings{})
	wantKind(t, err, kernel.KindInvalid)
	bad := access.SigninSettings{Passkey: true, SSO: &access.SSOSettingsView{On: true, Issuer: "http://id.example.com", ClientID: "c", ClientSecret: "s"}}
	_, err = e.sg.SetSettings(ctx, e.owner, bad)
	wantKind(t, err, kernel.KindInvalid)
	good := bad
	good.SSO = &access.SSOSettingsView{On: true, Name: "Acme SSO", Issuer: "https://id.example.com/", ClientID: "c", ClientSecret: "s",
		Domains: []string{"@Acme.dev"}, Only: true}
	out, err := e.sg.SetSettings(ctx, e.owner, good)
	if err != nil || out.SSO.ClientSecret != "" || out.SSO.Issuer != "https://id.example.com" || out.SSO.Domains[0] != "acme.dev" {
		t.Fatalf("saved settings = %+v %v", out.SSO, err)
	}
	m, _ := e.sg.Methods(ctx, browser())
	if !m.SSOOnly || m.Passkey || m.EmailLink || m.SSO.Name != "Acme SSO" {
		t.Fatalf("SSO only shows only SSO: %+v", m)
	}
	good.SSO.ClientSecret = ""
	if _, err := e.sg.SetSettings(ctx, e.owner, good); err != nil {
		t.Fatalf("an empty secret keeps the stored one: %v", err)
	}
}

func TestEmailNeedsASCII(t *testing.T) {
	for _, addr := range []string{"nguyễn@example.com", "a@việtnam.vn"} {
		if account.NormalizeEmail(addr) != "" {
			t.Errorf("account accepted %s", addr)
		}
		if _, err := access.NormalizeEmail(addr); err == nil || !strings.Contains(err.Error(), "ASCII") {
			t.Errorf("%s: %v", addr, err)
		}
	}
}
