package access_test

import (
	"net/url"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func TestResetEndsRecoveryCodes(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	codes, err := e.sg.NewRecoveryCodes(ctx, e.owner.Owner)
	must(t, err)
	must(t, e.Access.ResetPassword(ctx, "new owner password"))
	if _, err := e.passkeyLogin(t, browser()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sg.RecoverySignin(ctx, browser(), codes.Codes[0]); err == nil {
		t.Error("a recovery code made before the reset still signs in")
	}
}

// A phone sign-in code handed out before the reset must not sign a phone in after it.
func TestResetEndsPendingAppCode(t *testing.T) {
	e := newSigninEnv(t)
	verifier := kernel.NewSecret("")
	code, err := e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: access.PKCEChallenge(verifier), Redirect: "cadenza://signin"})
	must(t, err)
	u, _ := url.Parse(code.URL)
	must(t, e.Access.ResetPassword(ctx, "new owner password"))
	out, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantCode, Code: u.Query().Get("code"), Verifier: verifier})
	if err == nil {
		if _, err := e.Access.Authenticate(ctx, out.AccessToken); err == nil {
			t.Error("a phone code from before the reset signed a phone in after it")
		}
	}
}

// Signing in again on the same browser is not a new device.
func TestSameBrowserGetsNoSecondMail(t *testing.T) {
	for _, state := range []string{"active", "ended"} {
		t.Run(state, func(t *testing.T) {
			e := newSigninEnv(t)
			verifyOwnerEmail(t, e)
			g, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
			must(t, err)
			if state == "ended" {
				must(t, e.sg.EndDevice(ctx, e.owner, g.Device.ID))
			}
			before := len(e.SigninMail.Sent())
			c := browser()
			c.OldToken = g.Token
			_, _, err = e.sg.PasswordLogin(ctx, c, "correct horse battery")
			must(t, err)
			if n := len(e.SigninMail.Sent()) - before; n != 0 {
				t.Errorf("the same browser signing in again got %d new-device mails", n)
			}
			before = len(e.SigninMail.Sent())
			_, _, err = e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
			must(t, err)
			if len(e.SigninMail.Sent()) != before+1 {
				t.Error("want one notice for the new browser")
			}
		})
	}
}

func TestSameBrowserNewAccountGetsMail(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	_, _, err := ssoRound(t, e, browser(), nil, "good-code")
	must(t, err)
	owner, _, err := e.sg.PasswordLogin(ctx, browser(), "correct horse battery")
	must(t, err)
	c := browser()
	c.OldToken = owner.Token
	before := len(e.SigninMail.Sent())
	_, _, err = ssoRound(t, e, c, nil, "good-code")
	must(t, err)
	if sent := e.SigninMail.Sent()[before:]; len(sent) != 1 || sent[0].To != "mai@acme.dev" {
		t.Error("want one notice for the other account")
	}
}

func TestResetRollsBackRecoveryCodes(t *testing.T) {
	e := newSigninEnv(t)
	codes := e.addPasskey(t).RecoveryCodes
	svc := access.NewService(noLogStore{e.Store.Access()}, e.Clock, e.Bus)
	wantKind(t, svc.ResetPassword(ctx, "replacement password"), kernel.KindUnavailable)
	_, err := e.sg.RecoverySignin(ctx, browser(), codes[0])
	must(t, err)
}

// A device approved before the reset that has not collected its sign-in yet
// must not get one after it.
func TestResetEndsApprovedDeviceRequest(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, err := e.Access.RequestDevice(ctx, ask("Tablet"))
	must(t, err)
	_, err = e.Access.ApproveDevice(ctx, asOwner(owner), req.Code)
	must(t, err)
	must(t, e.Access.ResetPassword(ctx, "new owner password"))
	poll, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret)
	must(t, err)
	if poll.Out.Status != access.DeviceDenied || poll.Out.Token != "" || poll.Cookie != "" {
		t.Errorf("a device approved before the reset got %q after it", poll.Out.Status)
	}
	if list, err := e.Access.Devices(ctx, asOwner(owner)); err != nil || len(list.Devices) != 0 {
		t.Errorf("devices after the reset: %+v %v", list.Devices, err)
	}
}
