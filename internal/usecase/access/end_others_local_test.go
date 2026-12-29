package access_test

import (
	"context"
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

// inEachMode runs test on a server that starts in Local mode; change puts it
// in the mode under test, and back into Local mode when told so.
func inEachMode(t *testing.T, test func(t *testing.T, e *testkit.Env, owner kernel.OwnerID, sg *access.Signin, change func(back bool))) {
	for name, stays := range map[string]bool{"Local": true, "Public after Local": false} {
		t.Run(name, func(t *testing.T) {
			e, owner, _ := localEnv(t)
			local := true
			mode := func() bool { return local }
			e.Access.UseLocalMode(mode)
			sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Local: mode})
			test(t, e, owner, sg, func(back bool) { local = stays || back })
		})
	}
}

// Signing out everywhere else ends the other devices approved in Local mode
// too, and one that was approved but not collected its sign-in, whatever mode
// the server is in now.
func TestSignOutEverywhereElseEndsApprovedDevices(t *testing.T) {
	inEachMode(t, signOutElsewhereFromAnApprovedDevice)
}

func signOutElsewhereFromAnApprovedDevice(t *testing.T, e *testkit.Env, owner kernel.OwnerID, sg *access.Signin, change func(back bool)) {
	here, mine := connects(t, e, owner, "Pixel 9")
	_, other := connects(t, e, owner, "Old phone")
	waiting, err := e.Access.RequestDevice(ctx, ask("Tablet"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), waiting.Code); err != nil {
		t.Fatal(err)
	}
	change(false)
	p, err := e.Access.Authenticate(ctx, mine)
	if err != nil {
		t.Fatal(err)
	}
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
	change(true) // only a Local server hands over what was approved in Local mode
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
	inEachMode(t, signOutElsewhereFromAnApp)
}

func signOutElsewhereFromAnApp(t *testing.T, e *testkit.Env, owner kernel.OwnerID, sg *access.Signin, change func(back bool)) {
	_, browserToken := connects(t, e, owner, "Browser")
	p, err := e.Access.Authenticate(ctx, browserToken)
	if err != nil {
		t.Fatal(err)
	}
	change(false)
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

// In Public mode a device this account approved and that has not collected its
// sign-in yet is refused as well.
func TestSignOutEverywhereElseEndsAnApprovalNobodyCollected(t *testing.T) {
	e := newSigninEnv(t)
	req, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, err)
	_, err = e.Access.ApproveDevice(ctx, e.owner, req.Code)
	must(t, err)
	must(t, e.sg.EndOtherDevices(ctx, e.owner))
	if poll := collect(t, e, req); poll.Out.Status != access.DeviceDenied || poll.Out.Token != "" {
		t.Fatalf("the one that waited: status %q, a sign-in %t", poll.Out.Status, poll.Out.Token != "")
	}
	if list, err := e.sg.Devices(ctx, e.owner); err != nil || len(list.Devices) != 1 || !list.Devices[0].Current {
		t.Fatalf("still signed in: %+v %v", list, err)
	}
}

// goneMeanwhile is a store where the first approved device listed was removed
// by somebody else right after.
type goneMeanwhile struct{ access.Store }

func (s goneMeanwhile) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return s.Store.InTx(ctx, func(r access.Repo) error { return fn(goneRepo{r}) })
}

type goneRepo struct{ access.Repo }

func (r goneRepo) ListTrustedDevices(ctx context.Context, owner kernel.OwnerID) ([]access.TrustedDevice, error) {
	list, err := r.Repo.ListTrustedDevices(ctx, owner)
	if err != nil {
		return nil, err
	}
	return list, r.RemoveTrustedDevice(ctx, owner, list[0].ID, list[0].CreatedAt)
}

// A device removed while the others are signed out doesn't keep them signed in.
func TestSignOutEverywhereElseGoesOnPastARemovedDevice(t *testing.T) {
	e, owner, _ := localEnv(t)
	connects(t, e, owner, "Old phone")
	_, other := connects(t, e, owner, "Tablet")
	sg := access.NewSignin(access.SigninDeps{Store: goneMeanwhile{e.Store.Access()}, Clock: e.Clock, Pub: e.Bus})
	must(t, sg.EndOtherDevices(ctx, asOwner(owner)))
	_, err := e.Access.Authenticate(ctx, other)
	wantKind(t, err, kernel.KindUnauthorized)
}
