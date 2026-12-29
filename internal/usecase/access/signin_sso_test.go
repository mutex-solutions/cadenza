package access_test

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

const issuer = "https://id.acme.dev/realms/acme"

// withSSO turns SSO on for acme.dev with an admin group.
func withSSO(t *testing.T, e *signinEnv) {
	t.Helper()
	_, err := e.sg.SetSettings(ctx, e.owner, access.SigninSettings{Passkey: true, EmailLink: true, SSO: &access.SSOSettingsView{
		On: true, Name: "Acme SSO", Issuer: issuer, ClientID: "cadenza", ClientSecret: "s3cret", Domains: []string{"acme.dev"},
		AdminGroup: "cadenza-admins"}})
	if err != nil {
		t.Fatal(err)
	}
	e.sso.claims = access.SSOClaims{Issuer: issuer, Subject: "sub-mai", Email: "mai@acme.dev", EmailVerified: true, Name: "Mai"}
}

// ssoRound starts an SSO sign-in in c and comes back with code; the
// provider answers with e.sso.claims, given the nonce it was sent.
func ssoRound(t *testing.T, e *signinEnv, c access.Client, current *accessdomain.Principal, code string) (access.Grant, string, error) {
	t.Helper()
	out, err := e.sg.SSOStart(ctx, c, current, access.SSOStartInput{Return: "/settings"})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(out.URL)
	if e.sso.claims.Nonce == "" {
		e.sso.claims.Nonce = e.sso.lastReq.Nonce
		defer func() { e.sso.claims.Nonce = "" }()
	}
	return e.sg.SSOFinish(ctx, c, u.Query().Get("state"), code)
}

func TestSSOFirstSignInMakesAMember(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	beforeMail := len(e.SigninMail.Sent())
	g, next, err := ssoRound(t, e, browser(), nil, "good-code")
	wantNoDeviceNotice(t, e.SigninMail, beforeMail)
	if err != nil || next != "/settings" || g.Device.Method != access.MethodSSO || g.Device.Idle != accessdomain.SSOIdle {
		t.Fatalf("sso sign-in: %+v %q %v", g, next, err)
	}
	if access.PKCEChallenge(e.sso.verifier) != e.sso.lastReq.CodeChallenge || e.sso.lastReq.CodeChallenge == "" {
		t.Fatal("the code is redeemed with the verifier of the S256 challenge sent")
	}
	acct, _ := e.Store.Access().Account(ctx, g.Device.Account)
	if acct.Role != access.AccountMember || acct.Email != "mai@acme.dev" || acct.ID == e.owner.Owner {
		t.Fatalf("account = %+v", acct)
	}
	e.sso.claims.Email = "mai.new@acme.dev"
	e.sso.claims.Groups = []string{"cadenza-admins"}
	again, _, err := ssoRound(t, e, browser(), nil, "good-code")
	if err != nil || again.Device.Account != acct.ID {
		t.Fatalf("matched by issuer and subject, not email: %+v %v", again, err)
	}
	if acct, _ = e.Store.Access().Account(ctx, acct.ID); acct.Role != access.AccountAdmin {
		t.Fatal("the admin group makes an admin at sign-in")
	}
	e.sso.claims.Groups = nil
	_, _, _ = ssoRound(t, e, browser(), nil, "good-code")
	if acct, _ = e.Store.Access().Account(ctx, acct.ID); acct.Role != access.AccountMember {
		t.Fatal("leaving the admin group takes admin away at the next sign-in")
	}
	if n := e.sg.SSOJoined(); n != 1 {
		t.Fatalf("%d SSO accounts counted, want only the first sign-in's", n)
	}
}

func TestSSOExplainsUnverifiedEmailOnAnAllowedDomain(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	for _, verified := range []bool{false, true, false} {
		e.sso.claims.EmailVerified = verified
		_, _, err := ssoRound(t, e, browser(), nil, "good-code")
		if verified {
			must(t, err)
			continue
		}
		wantKind(t, err, kernel.KindForbidden)
		if refusal, ok := errors.AsType[*kernel.Error](err); !ok || refusal.Reason != kernel.ReasonSSONoEmail {
			t.Errorf("unverified email refusal: %v", err)
		}
	}
}

func TestSSORefusals(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	e.sso.claims.Nonce = "a nonce from another attempt"
	_, _, err := ssoRound(t, e, browser(), nil, "good-code")
	wantKind(t, err, kernel.KindUnauthorized)
	e.sso.claims.Nonce = ""

	e.sso.claims.Issuer = "https://evil.example.com"
	_, _, err = ssoRound(t, e, browser(), nil, "good-code")
	wantKind(t, err, kernel.KindUnauthorized)
	e.sso.claims.Issuer = issuer

	_, _, err = ssoRound(t, e, browser(), nil, "bad-code")
	wantKind(t, err, kernel.KindUnauthorized)

	out, _ := e.sg.SSOStart(ctx, browser(), nil, access.SSOStartInput{Return: "//evil.example.com"})
	u, _ := url.Parse(out.URL)
	other := browser()
	other.Binding = "another browser"
	_, _, err = e.sg.SSOFinish(ctx, other, u.Query().Get("state"), "good-code")
	wantKind(t, err, kernel.KindUnauthorized)

	e.sso.claims.Email, e.sso.claims.Subject = "eve@other.dev", "sub-eve"
	_, _, err = ssoRound(t, e, browser(), nil, "good-code")
	wantKind(t, err, kernel.KindForbidden)
	if refusal, ok := errors.AsType[*kernel.Error](err); !ok || refusal.Reason != kernel.ReasonSSOMayNotJoin {
		t.Errorf("domain refusal: %v", err)
	}

	if err := e.sg.SetEmail(ctx, e.owner.Owner, "boss@acme.dev"); err != nil {
		t.Fatal(err)
	}
	if err := e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)); err != nil {
		t.Fatal(err)
	}
	e.sso.claims.Email, e.sso.claims.Subject = "boss@acme.dev", "sub-boss"
	_, _, err = ssoRound(t, e, browser(), nil, "good-code")
	wantKind(t, err, kernel.KindConflict) // never matched by email alone
	g, _, err := ssoRound(t, e, browser(), e.owner, "good-code")
	if err != nil || g.Device.Account != e.owner.Owner {
		t.Fatalf("signed in, the owner connects their SSO account: %+v %v", g, err)
	}
	if n := e.sg.SSOJoined(); n != 0 {
		t.Fatalf("%d SSO accounts counted; refusals and a connected account make none", n)
	}
}

// A pending, unverified claim on an address never blocks the provider-verified
// person from joining, and the squatter cannot verify it afterwards.
func TestPendingEmailDoesNotBlockSSOFirstSignIn(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	if err := e.sg.SetEmail(ctx, e.owner.Owner, "mai@acme.dev"); err != nil {
		t.Fatal(err)
	}
	tok := verifyToken(t, e.SigninMail)
	g, _, err := ssoRound(t, e, browser(), nil, "good-code")
	if err != nil {
		t.Fatalf("SSO first sign-in by the real owner: %v", err)
	}
	if g.Device.Account == e.owner.Owner {
		t.Fatal("the SSO sign-in must not join the pending squatter's account")
	}
	acct, err := e.Store.Access().Account(ctx, g.Device.Account)
	if err != nil || acct.Email != "mai@acme.dev" {
		t.Fatalf("new SSO account = %+v %v", acct, err)
	}
	wantKind(t, e.sg.VerifyEmail(ctx, e.owner.Owner, tok), kernel.KindConflict)
}

func TestSSOOnlyKeepsTheOwnersRecovery(t *testing.T) {
	e := newSigninEnv(t)
	codes := e.addPasskey(t).RecoveryCodes
	withSSO(t, e)
	s, _ := e.sg.Settings(ctx)
	s.SSO.Only = true
	if _, err := e.sg.SetSettings(ctx, e.owner, s); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sg.RecoverySignin(ctx, browser(), codes[0]); err != nil {
		t.Fatalf("the owner can still recover with SSO only: %v", err)
	}
	g, _, err := ssoRound(t, e, browser(), nil, "good-code")
	if err != nil {
		t.Fatal(err)
	}
	member := e.auth(t, g.Token)
	if err := e.sg.SetEmail(ctx, member.Owner, "mai@acme.dev"); err != nil {
		t.Fatal(err)
	}
	before := len(e.SigninMail.Sent())
	if err := emailLink(e.sg, browser(), "mai@acme.dev"); err != nil || len(e.SigninMail.Sent()) != before {
		t.Fatalf("with SSO only, members get no email link: %v", err)
	}
	e.Clock.Advance(accessdomain.SSOIdle)
	_, err = e.Access.Authenticate(ctx, g.Token)
	wantKind(t, err, kernel.KindUnauthorized)
}

// appSignIn hands the owner's browser sign-in to an app and redeems it.
func appSignIn(t *testing.T, e *signinEnv) access.AppTokenOutput {
	t.Helper()
	verifier := kernel.NewSecret("")
	code, err := e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: access.PKCEChallenge(verifier), Redirect: "cadenza://signin"})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(code.URL)
	in := access.AppTokenInput{Grant: access.GrantCode, Code: u.Query().Get("code"), Verifier: "not the verifier", DeviceName: "Pixel 9"}
	_, err = e.sg.AppToken(ctx, browser(), in)
	wantKind(t, err, kernel.KindUnauthorized)
	code, _ = e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: access.PKCEChallenge(verifier), Redirect: "cadenza://signin"})
	u, _ = url.Parse(code.URL)
	in.Code, in.Verifier = u.Query().Get("code"), verifier
	out, err := e.sg.AppToken(ctx, browser(), in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.sg.AppToken(ctx, browser(), in); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a code works once: %v", err)
	}
	return out
}

func TestAppCodeOnlyRedirectsToTheAppLinks(t *testing.T) {
	e := newSigninEnv(t)
	challenge := access.PKCEChallenge("v")
	for _, redirect := range []string{
		"https://cadenza.test/blob/" + strings.Repeat("a", 64) + "?type=text/html",
		"https://cadenza.test/a/t_1",
		"https://cadenza.test/app/signin/extra",
		"https://cadenza.test/app/signin/",
		"https://cadenza.test/app%2Fsignin",
		"https://cadenza.test/app%2fsignin?state=s",
		"http://app.example.com/sources/callback",
		"https://user:pw@app.example.com/cb",
		"https://app.example.com/cb#frag",
		"javascript:alert(1)",
		"data:text/html,x",
		"https:///cb",
		"cadenza://elsewhere",
		"cadenza://signin/extra",
		"cadenza-dev://elsewhere",
		"cadenza-other://signin",
		// This server's own origin spelled another way.
		"https://cadenza.test:443/blob/x",
		"https://cadenza.test:/blob/x",
		"https://cadenza.test./blob/x",
		"https://CADENZA.test:0443/blob/x",
		"https://app.example.com:99999/cb",
		// Hosts a browser rewrites, maybe to this server's own.
		"https://cadenza\u3002test/sources/callback",
		"https://cadenza%E3%80%82test/sources/callback",
		"https://\uff43adenza.test/sources/callback",
		"https://caf\u00e9.example/sources/callback",
		"https://3405803783/sources/callback",
		"https://0xcb.0.0x71.7/sources/callback",
		"https://203.0.113.07/sources/callback",
	} {
		_, err := e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: challenge, Redirect: redirect})
		wantKind(t, err, kernel.KindInvalid)
	}
	for _, redirect := range []string{
		"cadenza://signin",
		"cadenza://signin?state=s",
		"cadenza-dev://signin?state=s",
		"https://cadenza.test/app/signin",
		"https://cadenza.test/app/signin?state=s",
		// A web app with several servers, on its own origin.
		"https://app.example.com/sources/callback?state=s",
		"http://localhost:5173/sources/callback",
		"https://xn--caf-dma.example/sources/callback",
		"https://203.0.113.7/sources/callback",
	} {
		out, err := e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: challenge, Redirect: redirect})
		if err != nil {
			t.Fatalf("%s: %v", redirect, err)
		}
		u, err := url.Parse(out.URL)
		if err != nil || u.Query().Get("code") == "" || u.Query().Get("state") != "s" && strings.Contains(redirect, "state=s") {
			t.Fatalf("%s -> %q", redirect, out.URL)
		}
	}
}

// A server's own address counts as its own however the configuration spells it.
func TestAppCodeKnowsItsOwnHostInAnySpelling(t *testing.T) {
	e := newSigninEnv(t)
	for own, redirect := range map[string]string{
		"https://caf\u00e9.example": "https://xn--caf-dma.example/sources/callback",
		"https://[2001:db8:0::7]":   "https://[2001:db8::7]/sources/callback",
	} {
		sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, BaseURL: own})
		_, err := sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: access.PKCEChallenge("v"), Redirect: redirect})
		if !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s took %s for another origin: %v", own, redirect, err)
		}
	}
}

// A code handed to a web app on another origin works only from that origin,
// once, with the app's verifier.
func TestWebAppCodeWorksOnlyFromItsOrigin(t *testing.T) {
	e := newSigninEnv(t)
	out, err := e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: access.PKCEChallenge("v"),
		Redirect: "https://APP.example.com/sources/callback"})
	must(t, err)
	u, _ := url.Parse(out.URL)
	code := u.Query().Get("code")
	in := access.AppTokenInput{Grant: access.GrantCode, Code: code, Verifier: "v", DeviceName: "Web"}
	from := func(origin string) access.Client { c := browser(); c.Origin = origin; return c }
	for _, origin := range []string{"", "https://evil.example.com", "https://app.example.com.evil.test", "http://app.example.com"} {
		_, err := e.sg.AppToken(ctx, from(origin), in)
		wantKind(t, err, kernel.KindUnauthorized)
	}
	bad := in
	bad.Verifier = "w"
	_, err = e.sg.AppToken(ctx, from("https://app.example.com"), bad)
	wantKind(t, err, kernel.KindUnauthorized)
	tok, err := e.sg.AppToken(ctx, from("https://app.example.com"), in)
	if err != nil || tok.AccessToken == "" {
		t.Fatalf("from its origin: %v", err)
	}
	// An explicit default port is the same origin the browser sends without it.
	out, err = e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: access.PKCEChallenge("v"),
		Redirect: "https://app.example.com:443/sources/callback"})
	must(t, err)
	u, _ = url.Parse(out.URL)
	ported := in
	ported.Code = u.Query().Get("code")
	if tok, err := e.sg.AppToken(ctx, from("https://app.example.com"), ported); err != nil || tok.AccessToken == "" {
		t.Fatalf("a :443 callback redeemed from its portless origin: %v", err)
	}
	if _, err := e.sg.AppToken(ctx, from("https://app.example.com"), in); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a code works once: %v", err)
	}
}

func TestAppCodeAndRenewal(t *testing.T) {
	e := newSigninEnv(t)
	_, err := e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: access.PKCEChallenge("v"), Redirect: "https://cadenza.test/cb"})
	wantKind(t, err, kernel.KindInvalid)
	first := appSignIn(t, e)
	if p := e.auth(t, first.AccessToken); p.Owner != e.owner.Owner {
		t.Fatal("the app is the owner")
	}
	e.Clock.Advance(accessdomain.AppAccessTTL)
	_, err = e.Access.Authenticate(ctx, first.AccessToken)
	wantKind(t, err, kernel.KindUnauthorized)
	second, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: first.RefreshToken})
	if err != nil || second.RefreshToken == first.RefreshToken {
		t.Fatalf("renewal gives a new refresh token: %v", err)
	}
	e.auth(t, second.AccessToken)
	list, _ := e.sg.Devices(ctx, e.owner)
	if !slices.ContainsFunc(list.Devices, func(d access.SigninDevice) bool { return d.Name == "Pixel 9" && d.Kind == accessdomain.DeviceApp }) {
		t.Fatalf("the app is a signed-in device: %+v", list)
	}
}

func TestRefreshTokenReuseSignsTheDeviceOut(t *testing.T) {
	e := newSigninEnv(t)
	first := appSignIn(t, e)
	second, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: first.RefreshToken})
	if err != nil {
		t.Fatal(err)
	}
	e.Clock.Advance(access.RefreshGrace + time.Second)
	told := e.ended(t)
	_, err = e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: first.RefreshToken})
	wantKind(t, err, kernel.KindUnauthorized)
	if e.ended(t) != told+1 {
		t.Error("the other apps aren't told")
	}
	_, err = e.Access.Authenticate(ctx, second.AccessToken)
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: second.RefreshToken})
	wantKind(t, err, kernel.KindUnauthorized)
	if k := e.logKinds(t); !slices.Contains(k, access.LogTokenReuse) {
		t.Fatalf("reuse is in the security log: %v", k)
	}
}

func TestRefreshTokenReplayWithinGraceReturnsSameTokens(t *testing.T) {
	e := newSigninEnv(t)
	first := appSignIn(t, e)
	second, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: first.RefreshToken})
	if err != nil || second.RefreshToken == first.RefreshToken {
		t.Fatalf("first refresh = %+v %v", second, err)
	}
	if want := int(accessdomain.AppAccessTTL / time.Second); first.ExpiresIn != want || second.ExpiresIn != want {
		t.Fatalf("the tokens last %d and %d s, want %d", first.ExpiresIn, second.ExpiresIn, want)
	}
	replay, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: first.RefreshToken})
	if err != nil {
		t.Fatalf("replay within grace: %v", err)
	}
	if replay != second {
		t.Fatalf("replay = %+v, want the same tokens %+v", replay, second)
	}
	if _, err := e.Access.Authenticate(ctx, second.AccessToken); err != nil {
		t.Fatalf("the device stays signed in: %v", err)
	}
	if k := e.logKinds(t); slices.Contains(k, access.LogTokenReuse) {
		t.Fatalf("a retry within grace must not be logged as reuse: %v", k)
	}
	e.Clock.Advance(access.RefreshGrace - time.Second)
	again, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: first.RefreshToken})
	if left := second.ExpiresIn - int((access.RefreshGrace-time.Second)/time.Second); again.ExpiresIn != left {
		t.Fatalf("the replayed token lasts %d s more, want %d", again.ExpiresIn, left)
	}
	again.ExpiresIn = second.ExpiresIn
	if err != nil || again != second {
		t.Fatalf("replay before the window ends = %+v %v", again, err)
	}
}

func TestRefreshTokenReplayWithAnOlderTokenIsRefused(t *testing.T) {
	e := newSigninEnv(t)
	first := appSignIn(t, e)
	second, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: first.RefreshToken})
	if err != nil {
		t.Fatal(err)
	}
	third, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: second.RefreshToken})
	if err != nil {
		t.Fatal(err)
	}
	// first is now two rotations old, still inside its grace window.
	_, err = e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: first.RefreshToken})
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.Access.Authenticate(ctx, third.AccessToken)
	wantKind(t, err, kernel.KindUnauthorized)
	if k := e.logKinds(t); !slices.Contains(k, access.LogTokenReuse) {
		t.Fatalf("reuse is in the security log: %v", k)
	}
}

// Two concurrent attempts with the same old token both get the same
// rotated tokens, and the device stays signed in.
func TestConcurrentRefreshReplayGetsSameTokens(t *testing.T) {
	e := newSigninEnv(t)
	first := appSignIn(t, e)
	var wg sync.WaitGroup
	start := make(chan struct{})
	outs := make([]access.AppTokenOutput, 2)
	errs := make([]error, 2)
	for i := range outs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			outs[i], errs[i] = e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: first.RefreshToken})
		}()
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("refresh %d: %v", i, err)
		}
	}
	if outs[0] != outs[1] {
		t.Fatalf("concurrent refreshes differed: %+v and %+v", outs[0], outs[1])
	}
	if _, err := e.Access.Authenticate(ctx, outs[0].AccessToken); err != nil {
		t.Fatalf("the device stays signed in: %v", err)
	}
	if k := e.logKinds(t); slices.Contains(k, access.LogTokenReuse) {
		t.Fatalf("a concurrent retry must not be logged as reuse: %v", k)
	}
}

// A sign-in handed to an app is only as fresh as the browser sign-in it came
// from: an old browser session can't mint a "fresh" app session to pass the
// step-up before deleting an account.
func TestHandedOffSignInIsAsOldAsItsBrowser(t *testing.T) {
	e := newSigninEnv(t)
	must(t, e.sg.RecentSignIn(ctx, e.owner))
	e.Clock.Advance(11 * time.Minute)
	wantKind(t, e.sg.RecentSignIn(ctx, e.owner), kernel.KindForbidden)
	verifier := kernel.NewSecret("")
	code, err := e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: access.PKCEChallenge(verifier), Redirect: "cadenza://signin"})
	must(t, err)
	u, _ := url.Parse(code.URL)
	out, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantCode, Code: u.Query().Get("code"), Verifier: verifier, DeviceName: "Pixel"})
	must(t, err)
	app := e.auth(t, out.AccessToken)
	wantKind(t, e.sg.RecentSignIn(ctx, app), kernel.KindForbidden)
}

// A company sign-in keeps the handle the company knows a new person by, not
// what their address says; it isn't live until they saw it.
func TestSSOKeepsTheCompanysName(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	if _, err := e.Accounts.SetMode(ctx, e.owner.Owner, account.ModePublic); err != nil {
		t.Fatal(err)
	}
	e.sg.OnSSOJoin(e.Sharing.KeepCompanyName)
	e.sso.claims.Username = `ACME\Long`
	g, _, err := ssoRound(t, e, browser(), nil, "good-code")
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.Sharing.People(ctx, g.Device.Account)
	if err != nil || p.Handle != "" || p.Suggested != "long" || p.SuggestedFrom != "company" || !p.AskHandle {
		t.Fatalf("%+v, %v", p.Names, err)
	}
	// Later sign-ins change nothing.
	e.sso.claims.Username = "other"
	if _, _, err := ssoRound(t, e, browser(), nil, "good-code"); err != nil {
		t.Fatal(err)
	}
	if again, err := e.Sharing.People(ctx, g.Device.Account); err != nil || again.Suggested != "long" {
		t.Fatalf("after signing in again %+v, %v", again.Names, err)
	}
}

// The saved client secret belongs to the provider it was entered for: another
// issuer needs its own, also when SSO is off in between.
func TestSSOSecretStaysWithItsIssuer(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	save := func(change func(*access.SSOSettingsView)) error {
		s, err := e.sg.Settings(ctx)
		must(t, err)
		change(s.SSO)
		_, err = e.sg.ChangeSettings(ctx, e.owner, access.SigninSettingsChange{SSO: s.SSO})
		return err
	}
	const other = "https://id.example.com"
	must(t, save(func(v *access.SSOSettingsView) { v.Name, v.Issuer = "Acme", issuer+"/" })) // the same issuer
	wantKind(t, save(func(v *access.SSOSettingsView) { v.Issuer = other }), kernel.KindInvalid)
	if s, _ := e.sg.Settings(ctx); s.SSO.Issuer != issuer {
		t.Fatalf("a refused change was saved: %+v", s.SSO)
	}
	must(t, save(func(v *access.SSOSettingsView) { v.On = false }))
	must(t, save(func(v *access.SSOSettingsView) { v.On = true })) // off and on keeps it
	must(t, save(func(v *access.SSOSettingsView) { v.On, v.Issuer = false, other }))
	wantKind(t, save(func(v *access.SSOSettingsView) { v.On = true }), kernel.KindInvalid)
	must(t, save(func(v *access.SSOSettingsView) { v.On, v.ClientSecret = true, "its own" }))
}

// Connecting a company account changes how the account signs in, so it needs
// what adding a passkey needs: the person's own sign-in from the last 10
// minutes, still there when the provider answers.
func TestConnectingSSONeedsARecentSignIn(t *testing.T) {
	refused := func(t *testing.T, e *signinEnv, p *accessdomain.Principal) {
		t.Helper()
		e.sso.lastReq = access.SSORequest{}
		_, err := e.sg.SSOStart(ctx, browser(), p, access.SSOStartInput{Return: "/admin/signin"})
		wantKind(t, err, kernel.KindForbidden)
		if refusal, ok := errors.AsType[*kernel.Error](err); !ok || !strings.Contains(refusal.Fix, "Sign in again") || refusal.Reason != kernel.ReasonSSOSignInAgain {
			t.Errorf("the refusal doesn't say what to do: %v", err)
		}
		if e.sso.lastReq.State != "" {
			t.Error("the browser was sent to the provider")
		}
		if _, err := e.Store.Access().SSOAccount(ctx, issuer, "sub-mai"); !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("the company account was connected: %v", err)
		}
	}
	t.Run("an old sign-in", func(t *testing.T) {
		e := newSigninEnv(t)
		withSSO(t, e)
		e.Clock.Advance(11 * time.Minute)
		refused(t, e, e.owner)
	})
	t.Run("a device approved by code", func(t *testing.T) {
		e := newSigninEnv(t)
		withSSO(t, e)
		_, _, out := letPhoneIn(t, e)
		refused(t, e, e.auth(t, out.Token))
	})
	t.Run("signed out meanwhile", func(t *testing.T) {
		e := newSigninEnv(t)
		withSSO(t, e)
		out, err := e.sg.SSOStart(ctx, browser(), e.owner, access.SSOStartInput{})
		must(t, err)
		must(t, e.sg.EndDevice(ctx, e.owner, e.owner.DeviceID))
		e.sso.claims.Nonce = e.sso.lastReq.Nonce
		u, _ := url.Parse(out.URL)
		_, _, err = e.sg.SSOFinish(ctx, browser(), u.Query().Get("state"), "good-code")
		wantKind(t, err, kernel.KindForbidden)
		if refusal, ok := errors.AsType[*kernel.Error](err); !ok || refusal.Reason != kernel.ReasonSSOSignInAgain {
			t.Errorf("the browser gets no reason: %v", err)
		}
	})
	t.Run("another company account than the one connected", func(t *testing.T) {
		e := newSigninEnv(t)
		withSSO(t, e)
		e.sso.claims.Issuer = issuer + "/" // as some providers write it
		_, _, err := ssoRound(t, e, browser(), e.owner, "good-code")
		must(t, err)
		e.Clock.Advance(11 * time.Minute)
		e.sso.claims.Subject = "sub-other"
		_, _, err = ssoRound(t, e, browser(), e.owner, "good-code")
		wantKind(t, err, kernel.KindForbidden)
	})
	t.Run("connected before", func(t *testing.T) {
		e := newSigninEnv(t)
		withSSO(t, e)
		_, _, err := ssoRound(t, e, browser(), e.owner, "good-code")
		must(t, err)
		e.Clock.Advance(11 * time.Minute)
		g, _, err := ssoRound(t, e, browser(), e.owner, "good-code")
		if err != nil || g.Device.Account != e.owner.Owner {
			t.Fatalf("signing in again with a connected company account: %+v %v", g, err)
		}
	})
}

// With SSO only on, only the owner can sign in again without a connected
// company account. Nobody else is told to sign out before SSO only is off.
func TestConnectingSSOWithSSOOnly(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	who := map[access.AccountRole]*accessdomain.Principal{access.AccountOwner: e.owner}
	for _, role := range []access.AccountRole{access.AccountAdmin, access.AccountMember} {
		id := kernel.OwnerID("o_" + string(role))
		acct := &access.Account{ID: id, Email: string(role) + "@acme.dev", Role: role, CreatedAt: e.Clock.Now()}
		must(t, e.Store.Access().InTx(ctx, func(r access.Repo) error { return r.CreateSigninAccount(ctx, acct) }))
		who[role] = &accessdomain.Principal{Owner: id, DeviceID: "d_old"}
	}
	for _, only := range []bool{false, true} {
		s, err := e.sg.Settings(ctx)
		must(t, err)
		s.SSO.Only = only
		_, err = e.sg.ChangeSettings(ctx, e.owner, access.SigninSettingsChange{SSO: s.SSO})
		must(t, err)
		if only {
			e.Clock.Advance(11 * time.Minute) // the owner's sign-in is old too
		}
		for role, p := range who {
			if role == access.AccountOwner && !only {
				continue
			}
			_, err = e.sg.SSOStart(ctx, browser(), p, access.SSOStartInput{})
			want := kernel.ReasonSSOSignInAgain
			if only && role != access.AccountOwner {
				want = kernel.ReasonSSOOnly
			}
			if refusal, ok := errors.AsType[*kernel.Error](err); !ok || refusal.Reason != want || strings.HasPrefix(refusal.Fix, "Sign in again") == (want == kernel.ReasonSSOOnly) {
				t.Errorf("SSO only %t, %s: %v", only, role, err)
			}
		}
	}
}

// Settings show whether a company account is connected, to everyone who signs in.
func TestPasskeysSayWhetherACompanyAccountIsConnected(t *testing.T) {
	e := newSigninEnv(t)
	company := func() *access.CompanyAccount {
		t.Helper()
		l, err := e.sg.Passkeys(ctx, e.owner.Owner)
		must(t, err)
		return l.SSO
	}
	if got := company(); got != nil {
		t.Fatalf("company sign-in is off: %+v", got)
	}
	withSSO(t, e)
	if got := company(); got == nil || *got != (access.CompanyAccount{Name: "Acme SSO"}) {
		t.Fatalf("before connecting: %+v", got)
	}
	e.sso.claims.Issuer = issuer + "/" // as some providers write it
	_, _, err := ssoRound(t, e, browser(), e.owner, "good-code")
	must(t, err)
	if got := company(); got == nil || !got.Connected {
		t.Fatalf("after connecting: %+v", got)
	}
}

// Connect never ends in another account than the one it was pressed in.
func TestConnectingSomebodyElsesCompanyAccount(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	_, _, err := ssoRound(t, e, browser(), nil, "good-code") // makes Mai's account
	must(t, err)
	g, _, err := ssoRound(t, e, browser(), e.owner, "good-code")
	if !kernel.HasReason(err, kernel.ReasonSSOElsewhere) {
		t.Fatalf("the owner connected Mai's company account: %+v %v", g, err)
	}
}
