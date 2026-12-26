package access_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func TestResetEndsSignins(t *testing.T) {
	e := newSigninEnv(t)
	phone := appSignIn(t, e)
	_, token := e.Owner(t)
	machine := e.Machine(t, "computer")
	key, _ := e.Session(t, machine, "one")
	must(t, e.Access.ResetPassword(ctx, "new owner password"))
	for kind, v := range map[string]string{"browser": token, "phone": phone.AccessToken, "machine": machine, "session": key} {
		if _, err := e.Access.Authenticate(ctx, v); err == nil {
			t.Errorf("%s still signed in", kind)
		}
	}
	if _, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: phone.RefreshToken}); err == nil {
		t.Error("renewed after reset")
	}
	if !slices.Contains(e.logKinds(t), "password_reset") {
		t.Error("no reset in security log")
	}
}

func TestRecoveryUpgrade(t *testing.T) {
	e := newSigninEnv(t)
	id := e.owner.Owner
	must(t, e.Store.Access().ReplaceRecoveryCodes(ctx, id, []string{kernel.HashSecret("abcdefghij")}, e.Clock.Now()))
	check := func(old bool) {
		t.Helper()
		list, err := e.sg.Passkeys(ctx, id)
		must(t, err)
		if list.OldRecoveryCodes != old {
			t.Error("wrong recovery reminder")
		}
	}
	check(true)
	_, err := e.sg.RecoverySignin(ctx, browser(), "ABCDE-FGHIJ")
	must(t, err)
	check(false)
	if _, err = e.sg.RecoverySignin(ctx, browser(), "abcdefghij"); err == nil {
		t.Error("used code worked twice")
	}
	codes, err := e.sg.NewRecoveryCodes(ctx, id)
	must(t, err)
	check(false)
	if n := len(strings.ReplaceAll(codes.Codes[0], "-", "")); n != 26 {
		t.Errorf("got %d base32 digits, want 26", n)
	}
}

func TestNewDeviceMail(t *testing.T) {
	e := newSigninEnv(t)
	must(t, e.sg.SetEmail(ctx, e.owner.Owner, "owner@example.com"))
	must(t, e.sg.VerifyEmail(ctx, e.owner.Owner, verifyToken(t, e.SigninMail)))
	before := len(e.SigninMail.Sent())
	g, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	must(t, err)
	e.auth(t, g.Token)
	mails := e.SigninMail.Sent()[before:]
	if len(mails) != 1 || mails[0].To != "owner@example.com" || !strings.Contains(mails[0].Text, "Firefox on Linux") {
		t.Errorf("got %d device notices, want one naming the browser", len(mails))
	}
}

func TestResetEndsLocalDevice(t *testing.T) {
	e, id, _ := localEnv(t)
	req, err := e.Access.RequestDevice(ctx, ask("Phone"))
	must(t, err)
	dev, err := e.Access.ApproveDevice(ctx, asOwner(id), req.Code)
	must(t, err)
	token := claimOnce(t, e, req, dev.ID)
	must(t, e.Access.ResetPassword(ctx, "another long password"))
	if _, err = e.Access.Authenticate(ctx, token); err == nil {
		t.Error("trusted device still signed in")
	}
}

func TestAppDeviceMail(t *testing.T) {
	e := newSigninEnv(t)
	verifyOwnerEmail(t, e)
	before := len(e.SigninMail.Sent())
	phone := appSignIn(t, e)
	_, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: phone.RefreshToken})
	must(t, err)
	if mails := e.SigninMail.Sent()[before:]; len(mails) != 1 || !strings.Contains(mails[0].Text, "Pixel 9") {
		t.Errorf("got %d notices for one phone", len(mails))
	}
}

func TestStoredPasskeyVerification(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	e.dev.PresenceOnly = true
	if _, err := e.passkeyLogin(t, browser()); err == nil {
		t.Error("stored passkey did not require verification")
	}
}

type noLogStore struct{ access.Store }
type noLogRepo struct{ access.Repo }

func (s noLogStore) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return s.Store.InTx(ctx, func(r access.Repo) error { return fn(noLogRepo{r}) })
}

func (noLogRepo) AppendSecurity(context.Context, *access.SecurityEntry) error {
	return kernel.Unavailable("log unavailable")
}

func TestResetNeedsSecurityLog(t *testing.T) {
	e := newSigninEnv(t)
	_, token := e.Owner(t)
	machine := e.Machine(t, "pc")
	key, _ := e.Session(t, machine, "agent")
	svc := access.NewService(noLogStore{e.Store.Access()}, e.Clock, e.Bus)
	wantKind(t, svc.ResetPassword(ctx, "replacement password"), kernel.KindUnavailable)
	for _, v := range []string{token, machine, key} {
		e.auth(t, v)
	}
	_, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	must(t, err)
}
