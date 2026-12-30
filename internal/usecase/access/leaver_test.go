package access_test

import (
	"net/url"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// ssoAdmin signs Mai in with SSO as a member of the admin group.
func ssoAdmin(t *testing.T, e *signinEnv) (access.Grant, *accessdomain.Principal) {
	t.Helper()
	withSSO(t, e)
	e.sso.claims.Groups = []string{"cadenza-admins"}
	g, _, err := ssoRound(t, e, browser(), nil, "good-code")
	if err != nil {
		t.Fatal(err)
	}
	return g, e.auth(t, g.Token)
}

// ssoMember signs Mai in with SSO outside the admin group.
func ssoMember(t *testing.T, e *signinEnv) *accessdomain.Principal {
	t.Helper()
	withSSO(t, e)
	g, _, err := ssoRound(t, e, browser(), nil, "good-code")
	if err != nil {
		t.Fatal(err)
	}
	return e.auth(t, g.Token)
}

// addPasskeyFor registers a passkey on e.dev for p.
func addPasskeyFor(t *testing.T, e *signinEnv, p *accessdomain.Principal) {
	t.Helper()
	start, err := e.sg.AddPasskeyStart(ctx, p, "Laptop")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := e.dev.Create(start.Options, origin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.sg.AddPasskeyFinish(ctx, p, access.CeremonyInput{CeremonyID: start.CeremonyID, Response: resp}); err != nil {
		t.Fatal(err)
	}
}

// promote makes mai an admin as the owner does in Settings → People.
func promote(t *testing.T, e *signinEnv, mai kernel.OwnerID) {
	t.Helper()
	if err := e.Accounts.SetRole(ctx, e.owner.Owner, mai, account.RoleAdmin); err != nil {
		t.Fatal(err)
	}
}

func roleOf(t *testing.T, e *signinEnv, id kernel.OwnerID) access.AccountRole {
	t.Helper()
	acct, err := e.Store.Access().Account(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return acct.Role
}

func TestRecoveryCodesObeySSOOnly(t *testing.T) {
	e := newSigninEnv(t)
	_, mai := ssoAdmin(t, e)
	codes, err := e.sg.NewRecoveryCodes(ctx, mai.Owner)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := e.sg.Settings(ctx)
	s.SSO.Only = true
	if _, err := e.sg.SetSettings(ctx, e.owner, s); err != nil {
		t.Fatal(err)
	}
	_, err = e.sg.RecoverySignin(ctx, browser(), codes.Codes[0])
	_, unknown := e.sg.RecoverySignin(ctx, browser(), "")
	sameRefusal(t, err, unknown)
	if roleOf(t, e, mai.Owner) != access.AccountAdmin {
		t.Fatal("a refused recovery changed the provider role")
	}
	s.SSO.Only = false
	_, err = e.sg.SetSettings(ctx, e.owner, s)
	must(t, err)
	g, err := e.sg.RecoverySignin(ctx, browser(), codes.Codes[0])
	must(t, err)
	if g.Device.Account != mai.Owner || !g.NeedsPasskey {
		t.Fatal("the unused code did not recover the account")
	}
	_, err = e.sg.RecoverySignin(ctx, browser(), codes.Codes[0])
	sameRefusal(t, err, unknown)
}

func TestRecoveryDropsTheProvidersAdminRole(t *testing.T) {
	e := newSigninEnv(t)
	_, mai := ssoAdmin(t, e)
	codes, err := e.sg.NewRecoveryCodes(ctx, mai.Owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.sg.RecoverySignin(ctx, browser(), codes.Codes[0]); err != nil {
		t.Fatal(err)
	}
	if acct, _ := e.Store.Access().Account(ctx, mai.Owner); acct.Role != access.AccountMember {
		t.Fatalf("a recovery code keeps no role the provider gave: %s", acct.Role)
	}
}

func TestPasskeyDropsTheProvidersAdminRole(t *testing.T) {
	e := newSigninEnv(t)
	_, mai := ssoAdmin(t, e)
	addPasskeyFor(t, e, mai)
	if _, err := e.passkeyLogin(t, browser()); err != nil {
		t.Fatal(err)
	}
	if got := roleOf(t, e, mai.Owner); got != access.AccountMember {
		t.Fatalf("a passkey keeps no role the provider gave: %s", got)
	}
}

func TestPasskeyKeepsAnAdminTheOwnerGave(t *testing.T) {
	e := newSigninEnv(t)
	_, mai := ssoAdmin(t, e)
	promote(t, e, mai.Owner) // the owner makes the provider's admin their own
	addPasskeyFor(t, e, mai)
	if _, err := e.passkeyLogin(t, browser()); err != nil {
		t.Fatal(err)
	}
	if got := roleOf(t, e, mai.Owner); got != access.AccountAdmin {
		t.Fatalf("a passkey took away an admin role the owner gave: %s", got)
	}
}

func TestRecoveryKeepsAnAdminTheOwnerGave(t *testing.T) {
	e := newSigninEnv(t)
	mai := ssoMember(t, e)
	promote(t, e, mai.Owner)
	codes, err := e.sg.NewRecoveryCodes(ctx, mai.Owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.sg.RecoverySignin(ctx, browser(), codes.Codes[0]); err != nil {
		t.Fatal(err)
	}
	if got := roleOf(t, e, mai.Owner); got != access.AccountAdmin {
		t.Fatalf("a recovery code took away an admin role the owner gave: %s", got)
	}
}

func TestSSOSignInKeepsAnAdminTheOwnerGave(t *testing.T) {
	e := newSigninEnv(t)
	mai := ssoMember(t, e)
	promote(t, e, mai.Owner)
	e.sso.claims.Groups = nil
	if _, _, err := ssoRound(t, e, browser(), nil, "good-code"); err != nil {
		t.Fatal(err)
	}
	if got := roleOf(t, e, mai.Owner); got != access.AccountAdmin {
		t.Fatalf("an SSO sign-in took away an admin role the owner gave: %s", got)
	}
}

func TestSSOMembershipIsCheckedAtEverySignIn(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	if _, _, err := ssoRound(t, e, browser(), nil, "good-code"); err != nil {
		t.Fatal(err)
	}
	e.sso.claims.Email = "mai@former-employer.dev"
	_, _, err := ssoRound(t, e, browser(), nil, "good-code")
	wantKind(t, err, kernel.KindForbidden)
}

func TestSSOSignInsHaveAMaximumAge(t *testing.T) {
	e := newSigninEnv(t)
	g, mai := ssoAdmin(t, e)
	if limit := g.Device.CreatedAt.Add(7 * 24 * time.Hour); !g.Device.ExpiresAt.Equal(limit) {
		t.Fatalf("an SSO browser session ends at %v, not %v", limit, g.Device.ExpiresAt)
	}
	// Hand over later, so a fresh seven days for the app would end too late.
	e.Clock.Advance(time.Hour)
	app := appSignInAs(t, e, mai)
	for e.Clock.Now().Add(accessdomain.SSOIdle / 2).Before(g.Device.ExpiresAt) {
		e.Clock.Advance(accessdomain.SSOIdle / 2)
		app = renewApp(t, e, app)
	}
	e.Clock.Advance(g.Device.ExpiresAt.Sub(e.Clock.Now()))
	_, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: app.RefreshToken})
	wantKind(t, err, kernel.KindUnauthorized)
}

func renewApp(t *testing.T, e *signinEnv, app access.AppTokenOutput) access.AppTokenOutput {
	t.Helper()
	next, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: app.RefreshToken})
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func TestSSOAppEndsAfterTwelveIdleHours(t *testing.T) {
	e := newSigninEnv(t)
	app := appSignInAs(t, e, ssoMember(t, e))
	e.Clock.Advance(11 * time.Hour)
	app = renewApp(t, e, app)
	e.Clock.Advance(12 * time.Hour)
	_, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: app.RefreshToken})
	wantKind(t, err, kernel.KindUnauthorized)
}

func TestAppRenewsAfterItsBrowserExpires(t *testing.T) {
	e := newSigninEnv(t)
	token := ownerToken(t, e)
	app := appSignIn(t, e)
	e.Clock.Advance(accessdomain.WebSessionTTL - time.Minute)
	app = renewApp(t, e, app)
	e.Clock.Advance(time.Minute)
	_, err := e.Access.Authenticate(ctx, token)
	wantKind(t, err, kernel.KindUnauthorized)
	e.auth(t, app.AccessToken)
	app = renewApp(t, e, app)
	e.auth(t, app.AccessToken)
}

func TestSigningOutTheBrowserEndsItsApps(t *testing.T) {
	e := newSigninEnv(t)
	token := ownerToken(t, e)
	app := appSignIn(t, e)
	e.auth(t, app.AccessToken)
	if err := e.sg.Signout(ctx, token); err != nil {
		t.Fatal(err)
	}
	_, err := e.Access.Authenticate(ctx, app.AccessToken)
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: app.RefreshToken})
	wantKind(t, err, kernel.KindUnauthorized)
}

func TestAnAppCannotSignAnotherAppIn(t *testing.T) {
	e := newSigninEnv(t)
	app := e.auth(t, appSignIn(t, e).AccessToken)
	_, err := e.sg.AppCode(ctx, app, access.AppCodeInput{Challenge: access.PKCEChallenge("v"), Redirect: "cadenza://signin"})
	wantKind(t, err, kernel.KindForbidden)
}

func TestLocalLogoutAndDeviceRemovalEndApps(t *testing.T) {
	e := newSigninEnv(t)
	e.Access.EnableLocalMode(access.NewConsoleKey())
	approve := func() (string, string) {
		req, err := e.Access.RequestDevice(ctx, ask("Tablet"))
		if err != nil {
			t.Fatal(err)
		}
		dev, err := e.Access.ApproveDevice(ctx, asOwner(e.owner.Owner), req.Code)
		if err != nil {
			t.Fatal(err)
		}
		poll, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret)
		if err != nil {
			t.Fatal(err)
		}
		return poll.Out.Token, dev.ID
	}
	token, _ := approve()
	app := appSignInAs(t, e, e.auth(t, token))
	if err := e.sg.Signout(ctx, token); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{token, app.AccessToken} {
		_, err := e.Access.Authenticate(ctx, tok)
		wantKind(t, err, kernel.KindUnauthorized)
	}

	token, id := approve()
	app = appSignInAs(t, e, e.auth(t, token))
	if err := e.Access.RemoveDevice(ctx, e.owner, id); err != nil {
		t.Fatal(err)
	}
	_, err := e.Access.Authenticate(ctx, app.AccessToken)
	wantKind(t, err, kernel.KindUnauthorized)
}

// appSignInAs hands p's sign-in to an app and redeems it.
func appSignInAs(t *testing.T, e *signinEnv, p *accessdomain.Principal) access.AppTokenOutput {
	t.Helper()
	verifier := kernel.NewSecret("")
	code, err := e.sg.AppCode(ctx, p, access.AppCodeInput{Challenge: access.PKCEChallenge(verifier), Redirect: "cadenza://signin"})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(code.URL)
	out, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantCode, Code: u.Query().Get("code"), Verifier: verifier})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// ownerToken signs the owner in on a fresh browser and returns its token,
// replacing e.owner.
func ownerToken(t *testing.T, e *signinEnv) string {
	t.Helper()
	g, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	e.owner = e.auth(t, g.Token)
	return g.Token
}
