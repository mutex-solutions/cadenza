package access_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// connects approves a device of owner's in Local mode and returns its id and
// sign-in.
func connects(t *testing.T, e *testkit.Env, owner kernel.OwnerID, name string) (id, token string) {
	t.Helper()
	req, err := e.Access.RequestDevice(ctx, ask(name))
	if err != nil {
		t.Fatal(err)
	}
	dev, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code)
	if err != nil {
		t.Fatal(err)
	}
	return dev.ID, claimOnce(t, e, req, dev.ID)
}

func localSignin(e *testkit.Env) *access.Signin {
	return access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Local: localMode})
}

// On a Local server signing out everywhere else ends the other approved devices
// too, and one that was approved but not collected its sign-in.
func TestSignOutEverywhereElseEndsApprovedDevices(t *testing.T) {
	e, owner, _ := localEnv(t)
	here, mine := connects(t, e, owner, "Pixel 9")
	_, other := connects(t, e, owner, "Old phone")
	waiting, err := e.Access.RequestDevice(ctx, ask("Tablet"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), waiting.Code); err != nil {
		t.Fatal(err)
	}
	p, err := e.Access.Authenticate(ctx, mine)
	if err != nil {
		t.Fatal(err)
	}
	sg := localSignin(e)
	before, err := sg.SecurityLog(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second finds nobody else
		if err := sg.EndOtherDevices(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.Access.Authenticate(ctx, mine); err != nil {
		t.Errorf("the device that asked: %v", err)
	}
	_, err = e.Access.Authenticate(ctx, other)
	wantKind(t, err, kernel.KindUnauthorized)
	if poll, err := e.Access.PollDevice(ctx, waiting.RequestID, waiting.Secret); err != nil || poll.Out.Status != access.DeviceDenied {
		t.Errorf("the one that waited: %+v %v", poll, err)
	}
	if list, err := e.Access.Devices(ctx, owner); err != nil || len(list.Devices) != 1 || list.Devices[0].ID != here {
		t.Errorf("still listed: %+v %v", list, err)
	}
	after, err := sg.SecurityLog(ctx, owner)
	if err != nil || len(after.Entries) != len(before.Entries)+1 {
		t.Errorf("the log has %d lines more, want 1: %v", len(after.Entries)-len(before.Entries), err)
	}
}

// An app that was handed its sign-in by an approved device stays, and the
// device is signed out as a browser would be.
func TestSignOutEverywhereElseFromAnAppOfAnApprovedDevice(t *testing.T) {
	e, owner, _ := localEnv(t)
	_, browserToken := connects(t, e, owner, "Browser")
	p, err := e.Access.Authenticate(ctx, browserToken)
	if err != nil {
		t.Fatal(err)
	}
	sg := localSignin(e)
	verifier := kernel.NewSecret("")
	code, err := sg.AppCode(ctx, p, access.AppCodeInput{Challenge: access.PKCEChallenge(verifier), Redirect: "cadenza://signin"})
	if err != nil {
		t.Fatal(err)
	}
	_, token, _ := strings.Cut(code.URL, "code=")
	token, _, _ = strings.Cut(token, "&")
	app, err := sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantCode, Code: token, Verifier: verifier, DeviceName: "Phone"})
	if err != nil {
		t.Fatal(err)
	}
	var asked *accessdomain.Principal
	if asked, err = e.Access.Authenticate(ctx, app.AccessToken); err != nil {
		t.Fatal(err)
	}
	if err := sg.EndOtherDevices(ctx, asked); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.Authenticate(ctx, app.AccessToken); err != nil {
		t.Errorf("the app that asked: %v", err)
	}
	_, err = e.Access.Authenticate(ctx, browserToken)
	wantKind(t, err, kernel.KindUnauthorized)
}
