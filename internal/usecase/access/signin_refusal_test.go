// A refused sign-in must neither identify nor spend the credential.

package access_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func sameRefusal(t *testing.T, got, unknown error) {
	t.Helper()
	var a, b *kernel.Error
	if !errors.As(got, &a) || !errors.As(unknown, &b) || a.Kind != kernel.KindUnauthorized || a.Kind != b.Kind || a.Msg != b.Msg || a.Fix != b.Fix {
		t.Fatalf("refused: %v, unknown: %v", got, unknown)
	}
}

func wantSigninMessage(t *testing.T, err error, kind kernel.Kind, msg, fix string) {
	t.Helper()
	var e *kernel.Error
	if !errors.As(err, &e) || e.Kind != kind || !strings.Contains(e.Msg, msg) || !strings.Contains(e.Fix, fix) {
		t.Errorf("want %s mentioning %q with fix %q, got %v", kind, msg, fix, err)
	}
}

func TestRemovedPasskeySuggestsAnotherMethod(t *testing.T) {
	e := newSigninEnv(t)
	added := e.addPasskey(t)
	must(t, e.sg.RemovePasskey(ctx, e.owner.Owner, added.Passkey.ID))
	_, err := e.passkeyLogin(t, browser())
	wantSigninMessage(t, err, kernel.KindUnauthorized, "could not be verified", "sign in another way")
}

func TestRevokedInviteExplainsWhyTheEmailLinkFailed(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	inv, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: codeAddr})
	must(t, err)
	token := strings.TrimPrefix(inv.Link, e.BaseURL+account.InvitePath)
	must(t, e.Signin.InviteEmailLink(ctx, browser(), token))
	link := linkToken(t, e.SigninMail)
	must(t, e.Accounts.RevokeInvite(ctx, owner, inv.ID))
	_, err = e.Signin.EmailLinkFinish(ctx, browser(), link)
	wantSigninMessage(t, err, kernel.KindNotFound, "invite link is not valid", "ask whoever invited you for a new one")
	_, err = e.Signin.EmailLinkFinish(ctx, browser(), link)
	wantKind(t, err, kernel.KindUnauthorized)
}

func TestSpentProofReturnsSignupError(t *testing.T) {
	for _, method := range []string{"code", "link"} {
		t.Run(method, func(t *testing.T) {
			e := newSignupEnv(t, true)
			refused := kernel.Forbidden("sign-up refused")
			if method == "link" {
				refused = kernel.Unauthorized("sign-up refused")
			}
			e.sg.OnSignUp(func(context.Context, kernel.OwnerID) error { return refused })
			sent, err := e.sg.EmailLink(ctx, browser(), codeAddr, "")
			must(t, err)
			code, link := mailCode(t, e.SigninMail), linkToken(t, e.SigninMail)
			if method == "link" {
				_, err = e.sg.EmailLinkFinish(ctx, browser(), link)
			} else {
				_, err = e.sg.EmailCodeSignin(ctx, browser(), sent.Attempt, code)
			}
			if !errors.Is(err, refused) {
				t.Errorf("want the sign-up error, got %v", err)
			}
			_, err = e.sg.EmailCodeSignin(ctx, browser(), sent.Attempt, code)
			wantKind(t, err, kernel.KindUnauthorized)
		})
	}
}

func TestOldAddressCannotSignInAfterEmailChange(t *testing.T) {
	e := codeEnv(t)
	attempt, code := e.ask(t, browser())
	link := linkToken(t, e.SigninMail)
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "new@example.com"))
	must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)))
	_, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.sg.EmailLinkFinish(ctx, browser(), link)
	wantKind(t, err, kernel.KindUnauthorized)
}

func TestSuspendedRecoveryKeepsCodeAndRole(t *testing.T) {
	e := newSigninEnv(t)
	_, p := ssoAdmin(t, e)
	codes, err := e.sg.NewRecoveryCodes(ctx, p.Owner)
	must(t, err)
	must(t, e.Accounts.Suspend(ctx, e.owner.Owner, p.Owner, account.SuspendInput{Suspended: true}))
	_, err = e.sg.RecoverySignin(ctx, browser(), codes.Codes[0])
	_, unknown := e.sg.RecoverySignin(ctx, browser(), "")
	sameRefusal(t, err, unknown)
	if roleOf(t, e, p.Owner) != access.AccountAdmin {
		t.Fatal("a refused sign-in changed the role")
	}
	must(t, e.Accounts.Suspend(ctx, e.owner.Owner, p.Owner, account.SuspendInput{}))
	_, err = e.sg.RecoverySignin(ctx, browser(), codes.Codes[0])
	must(t, err)
}

func TestPasskeyChallengeSurvivesRefusal(t *testing.T) {
	e := newSigninEnv(t)
	p := ssoMember(t, e)
	addPasskeyFor(t, e, p)
	start, err := e.sg.PasskeyLoginStart(ctx)
	must(t, err)
	resp, err := e.dev.Get(start.Options, origin)
	must(t, err)
	in := access.CeremonyInput{CeremonyID: start.CeremonyID, Response: resp}
	st, err := e.sg.Settings(ctx)
	must(t, err)
	st.SSO.Only = true
	_, err = e.sg.SetSettings(ctx, e.owner, st)
	must(t, err)
	_, err = e.sg.PasskeyLoginFinish(ctx, browser(), in)
	_, unknown := e.sg.PasskeyLoginFinish(ctx, browser(), access.CeremonyInput{})
	sameRefusal(t, err, unknown)
	st.SSO.Only = false
	_, err = e.sg.SetSettings(ctx, e.owner, st)
	must(t, err)
	_, err = e.sg.PasskeyLoginFinish(ctx, browser(), in)
	must(t, err)
	_, err = e.sg.PasskeyLoginFinish(ctx, browser(), in)
	sameRefusal(t, err, unknown)
}

func TestEmailProofSurvivesRefusal(t *testing.T) {
	for _, method := range []string{"code", "link", "app"} {
		t.Run(method, func(t *testing.T) {
			e := newSigninEnv(t)
			ssoMember(t, e)
			key := ""
			if method == "app" {
				key = appKey
			}
			sent, err := e.sg.EmailLink(ctx, browser(), e.sso.claims.Email, key)
			must(t, err)
			proof := mailCode(t, e.SigninMail)
			if method == "link" {
				proof = linkToken(t, e.SigninMail)
			}
			finish := func(value string) error {
				switch method {
				case "link":
					_, err := e.sg.EmailLinkFinish(ctx, browser(), value)
					return err
				case "app":
					_, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantEmailCode, Attempt: sent.Attempt, Code: value, AppKey: key})
					return err
				}
				_, err := e.sg.EmailCodeSignin(ctx, browser(), sent.Attempt, value)
				return err
			}
			st, err := e.sg.Settings(ctx)
			must(t, err)
			st.SSO.Only = true
			_, err = e.sg.SetSettings(ctx, e.owner, st)
			must(t, err)
			sameRefusal(t, finish(proof), finish(otherCode(proof)))
			st.SSO.Only = false
			_, err = e.sg.SetSettings(ctx, e.owner, st)
			must(t, err)
			must(t, finish(proof))
			wantKind(t, finish(proof), kernel.KindUnauthorized)
		})
	}
}

func TestRefusalPreservesLastEmailTry(t *testing.T) {
	e := newSigninEnv(t)
	p := ssoMember(t, e)
	sent, err := e.sg.EmailLink(ctx, browser(), e.sso.claims.Email, "")
	must(t, err)
	code := mailCode(t, e.SigninMail)
	for i := 1; i < access.EmailCodeTries; i++ {
		_, err = e.sg.EmailCodeSignin(ctx, browser(), sent.Attempt, otherCode(code))
		wantKind(t, err, kernel.KindUnauthorized)
	}
	_, err = e.sg.EmailCodeSignin(ctx, otherBrowser(), sent.Attempt, code)
	wantSigninMessage(t, err, kernel.KindUnauthorized, "asked for somewhere else", "enter it where you asked for it")
	must(t, e.Accounts.Suspend(ctx, e.owner.Owner, p.Owner, account.SuspendInput{Suspended: true}))
	_, err = e.sg.EmailCodeSignin(ctx, browser(), sent.Attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	must(t, e.Accounts.Suspend(ctx, e.owner.Owner, p.Owner, account.SuspendInput{}))
	_, err = e.sg.EmailCodeSignin(ctx, browser(), sent.Attempt, code)
	must(t, err)
}

func appHandoff(t *testing.T, e *signinEnv, p *accessdomain.Principal) access.AppTokenInput {
	t.Helper()
	out, err := e.sg.AppCode(ctx, p, access.AppCodeInput{Challenge: access.PKCEChallenge("v"), Redirect: "cadenza://signin"})
	must(t, err)
	u, err := url.Parse(out.URL)
	must(t, err)
	return access.AppTokenInput{Grant: access.GrantCode, Code: u.Query().Get("code"), Verifier: "v"}
}

func TestDeletedMemberCannotUseOutstandingProofs(t *testing.T) {
	e := newSigninEnv(t)
	p := ssoMember(t, e)
	codes, err := e.sg.NewRecoveryCodes(ctx, p.Owner)
	must(t, err)
	sent, err := e.sg.EmailLink(ctx, browser(), e.sso.claims.Email, "")
	must(t, err)
	code := mailCode(t, e.SigninMail)
	in := appHandoff(t, e, p)
	must(t, e.Accounts.DeleteMember(ctx, e.owner.Owner, p.Owner, e.sso.claims.Email))
	_, err = e.sg.RecoverySignin(ctx, browser(), codes.Codes[0])
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.sg.EmailCodeSignin(ctx, browser(), sent.Attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = e.sg.AppToken(ctx, browser(), in)
	wantKind(t, err, kernel.KindUnauthorized)
}

func TestAppCodeRefusalLooksLikeUnknownCode(t *testing.T) {
	e := newSigninEnv(t)
	p := ssoMember(t, e)
	in := appHandoff(t, e, p)
	_, unknown := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantCode})
	in.Verifier = "wrong"
	_, err := e.sg.AppToken(ctx, browser(), in)
	sameRefusal(t, err, unknown)
	must(t, e.Accounts.Suspend(ctx, e.owner.Owner, p.Owner, account.SuspendInput{Suspended: true}))
	in.Verifier = "v"
	_, err = e.sg.AppToken(ctx, browser(), in)
	sameRefusal(t, err, unknown)
}

func TestSetupRefusalKeepsEmailCode(t *testing.T) {
	e, sg := ownerSetupEnv(t)
	sent, err := sg.SetupEmailLink(ctx, browser(), ownerAddr)
	must(t, err)
	code := mailCode(t, e.SigninMail)
	changed := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Local: localMode, OwnerEmail: "new@example.com"})
	_, err = changed.TakeSetupCode(ctx, browser(), sent.Attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	_, err = sg.TakeSetupCode(ctx, browser(), sent.Attempt, code)
	must(t, err)
}

type failDeviceStore struct{ access.Store }
type failDeviceRepo struct{ access.Repo }

func (s failDeviceStore) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return s.Store.InTx(ctx, func(r access.Repo) error { return fn(failDeviceRepo{r}) })
}

func (failDeviceRepo) CreateSigninDevice(context.Context, *accessdomain.Device) error {
	return kernel.Unavailable("device store unavailable")
}

func TestFailedDeviceWriteRollsBackRecovery(t *testing.T) {
	e := newSigninEnv(t)
	codes, err := e.sg.NewRecoveryCodes(ctx, e.owner.Owner)
	must(t, err)
	sg := access.NewSignin(access.SigninDeps{Store: failDeviceStore{e.Store.Access()}, Clock: e.Clock, Pub: e.Bus})
	before := len(e.logKinds(t))
	g, err := sg.RecoverySignin(ctx, browser(), codes.Codes[0])
	wantKind(t, err, kernel.KindUnavailable)
	if g.Token != "" || len(e.logKinds(t)) != before {
		t.Fatal("a failed device write left a token or security log entry")
	}
	_, err = e.sg.RecoverySignin(ctx, browser(), codes.Codes[0])
	must(t, err)
}

func TestSignupProofSurvivesSuspensionOfNewAccount(t *testing.T) {
	e := newSignupEnv(t, true)
	sent, err := e.sg.EmailLink(ctx, browser(), codeAddr, "")
	must(t, err)
	code := mailCode(t, e.SigninMail)
	id, _ := e.Member(t, codeAddr, account.RoleMember)
	owner, err := e.Access.Authenticate(ctx, e.ownerT)
	must(t, err)
	must(t, e.Accounts.Suspend(ctx, owner.Owner, id, account.SuspendInput{Suspended: true}))
	_, err = e.sg.EmailCodeSignin(ctx, browser(), sent.Attempt, code)
	wantKind(t, err, kernel.KindUnauthorized)
	if len(e.joined) != 0 {
		t.Fatal("a refused sign-in ran the sign-up hook")
	}
	must(t, e.Accounts.Suspend(ctx, owner.Owner, id, account.SuspendInput{}))
	g, err := e.sg.EmailCodeSignin(ctx, browser(), sent.Attempt, code)
	must(t, err)
	if g.Device.Account != id {
		t.Fatal("the proof did not sign in the existing account")
	}
}
