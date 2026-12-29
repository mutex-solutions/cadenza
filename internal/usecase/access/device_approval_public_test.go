package access_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Approval by code in Public mode: a signed-in device lets a new phone or
// browser into its own account.

// collect is the new device collecting its approval.
func collect(t *testing.T, e *signinEnv, req access.DeviceRequestOutput) access.DevicePoll {
	t.Helper()
	poll, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret)
	if err != nil {
		t.Fatal(err)
	}
	return poll
}

// letPhoneIn is the owner's browser approving a phone that asked; it returns
// the request, the phone's id among the account's clients and what it collected.
func letPhoneIn(t *testing.T, e *signinEnv) (access.DeviceRequestOutput, string, access.DevicePollOutput) {
	t.Helper()
	req, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	if err != nil {
		t.Fatal(err)
	}
	dev, err := e.Access.ApproveDevice(ctx, e.owner, req.Code)
	if err != nil {
		t.Fatal(err)
	}
	poll := collect(t, e, req)
	if poll.Out.Status != access.DeviceApproved || poll.Out.DeviceID != dev.ID || poll.Cookie != "" {
		t.Fatalf("phone's sign-in: status %q device %q cookie %t", poll.Out.Status, poll.Out.DeviceID, poll.Cookie != "")
	}
	return req, dev.ID, poll.Out
}

func TestCodeIsLookedUpNotListed(t *testing.T) {
	e := newSigninEnv(t)
	req, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := e.Access.PendingDevices(ctx); len(p.Requests) != 0 {
		t.Fatalf("nobody is shown a list of requests in Public mode: %+v", p)
	}
	seen, err := e.Access.LookupDevice(ctx, e.owner, req.Code)
	if err != nil || seen.Name != "Fold" || seen.Kind != access.DeviceKindPhone || seen.Where != "192.168.1.20" {
		t.Fatalf("lookup: %+v %v", seen, err)
	}
	if poll := collect(t, e, req); poll.Out.Status != access.DevicePending {
		t.Fatalf("looking a code up approves nothing: %+v", poll)
	}
}

func TestBrowserApprovesAPhoneByCode(t *testing.T) {
	e := newSigninEnv(t)
	req, id, out := letPhoneIn(t, e)
	if _, err := e.Access.ApproveDevice(ctx, e.owner, req.Code); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a code works once: %v", err)
	}
	if !strings.HasPrefix(out.Token, accessdomain.PrefixAppAccess) || !strings.HasPrefix(out.RefreshToken, accessdomain.PrefixRefresh) {
		t.Fatal("the phone gets an app sign-in: an access and a refresh token")
	}
	if want := kernel.Millis(e.Clock.Now().Add(accessdomain.AppAccessTTL)); out.Expires != want {
		t.Fatalf("access token expires %d, want %d", out.Expires, want)
	}
	if req.ExpiresIn != 600 || out.ExpiresIn != int(accessdomain.AppAccessTTL/time.Second) {
		t.Fatalf("the code lasts %d s and the token %d s", req.ExpiresIn, out.ExpiresIn)
	}
	if _, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("second collect: %v", err)
	}
	phone := e.auth(t, out.Token)
	if phone.Owner != e.owner.Owner || phone.DeviceID != id || phone.Role != accessdomain.RoleOwner {
		t.Fatalf("phone signs in as %+v", phone)
	}
	next, err := e.sg.AppToken(ctx, browser(), access.AppTokenInput{Grant: access.GrantRefresh, RefreshToken: out.RefreshToken})
	if err != nil || next.AccessToken == "" {
		t.Fatalf("refresh: %v", err)
	}
	e.auth(t, next.AccessToken)
}

func TestApprovedPhoneIsListedAndLogged(t *testing.T) {
	e := newSigninEnv(t)
	_, id, _ := letPhoneIn(t, e)
	list, _ := e.sg.Devices(ctx, e.owner)
	var row *access.SigninDevice
	for i := range list.Devices {
		if list.Devices[i].ID == id {
			row = &list.Devices[i]
		}
	}
	if row == nil || row.Name != "Fold" || row.Kind != string(accessdomain.DeviceApp) || row.Where != "192.168.1.20" {
		t.Fatalf("Clients list: %+v", list.Devices)
	}
	log, _ := e.sg.SecurityLog(ctx, e.owner.Owner)
	logged := false
	for _, entry := range log.Entries {
		logged = logged || entry.Kind == access.LogSignin && entry.Method == access.MethodCode && entry.Device == "Fold" &&
			strings.HasPrefix(entry.Detail, "approved by code on ")
	}
	if !logged {
		t.Fatalf("security log: %+v", log.Entries)
	}
}

func TestApprovedPhoneIsItsOwnClient(t *testing.T) {
	e := newSigninEnv(t)
	_, id, out := letPhoneIn(t, e)
	phone := e.auth(t, out.Token)

	// The person's own sign-in is fresh; the phone they let in never is.
	if err := e.sg.RecentSignIn(ctx, e.owner); err != nil {
		t.Fatalf("the approver's sign-in: %v", err)
	}
	wantKind(t, e.sg.RecentSignIn(ctx, phone), kernel.KindForbidden)

	// Signing the approving browser out leaves the phone signed in: it is
	// its own client, ended from the Clients list.
	must(t, e.sg.EndDevice(ctx, phone, e.owner.DeviceID))
	e.auth(t, out.Token)
	must(t, e.sg.EndDevice(ctx, e.auth(t, ownerToken(t, e)), id))
	if _, err := e.Access.Authenticate(ctx, out.Token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("phone after it was signed out: %v", err)
	}
}

func TestPhoneApprovesABrowserByCode(t *testing.T) {
	e := newSigninEnv(t)
	phone := e.auth(t, appSignIn(t, e).AccessToken)
	req, _ := e.Access.RequestDevice(ctx, access.DeviceAsk{Name: "Firefox on Linux", Kind: access.DeviceKindBrowser, InstallID: installB})
	dev, err := e.Access.ApproveDevice(ctx, phone, strings.ToLower(req.Code))
	if err != nil {
		t.Fatal(err)
	}
	poll := collect(t, e, req)
	out := poll.Out
	if out.Status != access.DeviceApproved || out.RefreshToken != "" || !strings.HasPrefix(out.Token, accessdomain.PrefixWebSession) ||
		poll.Cookie != out.Token || !poll.CookieUntil.After(e.Clock.Now()) {
		t.Fatalf("browser's sign-in: status %q refresh %t until %v", out.Status, out.RefreshToken != "", poll.CookieUntil)
	}
	p := e.auth(t, out.Token)
	if p.Owner != e.owner.Owner || p.DeviceID != dev.ID || !isClient(p, dev.ID, dev.Name) {
		t.Fatalf("browser signs in as %+v", p)
	}
	// The new browser can let another device in, and that one isn't fresh either.
	again, _ := e.Access.RequestDevice(ctx, install("Tablet", installA))
	if _, err := e.Access.ApproveDevice(ctx, p, again.Code); err != nil {
		t.Fatal(err)
	}
	tablet := e.auth(t, collect(t, e, again).Out.Token)
	wantKind(t, e.sg.RecentSignIn(ctx, tablet), kernel.KindForbidden)
}

// The approver has to be signed in still when the new device collects: an
// approval made from a stolen session ends with it.
func TestApprovalByCodeEndsWithTheApprover(t *testing.T) {
	e := newSigninEnv(t)
	token := ownerToken(t, e)
	req, _ := e.Access.RequestDevice(ctx, install("Fold", installA))
	if _, err := e.Access.ApproveDevice(ctx, e.owner, req.Code); err != nil {
		t.Fatal(err)
	}
	must(t, e.sg.Signout(ctx, token))
	if poll := collect(t, e, req); poll.Out.Status != access.DeviceDenied || poll.Out.Token != "" {
		t.Fatalf("collected after the approver signed out: %q", poll.Out.Status)
	}
	if poll := collect(t, e, req); poll.Out.Status != access.DeviceDenied {
		t.Fatalf("asked again: %q", poll.Out.Status)
	}
	ownerToken(t, e)
	if list, _ := e.sg.Devices(ctx, e.owner); len(list.Devices) != 2 {
		t.Fatalf("a refused device was added: %+v", list.Devices)
	}
}

func TestDenyAndCancelByCodeInPublicMode(t *testing.T) {
	e := newSigninEnv(t)
	req, _ := e.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, e.Access.DenyDevice(ctx, e.owner, req.Code))
	if poll := collect(t, e, req); poll.Out.Status != access.DeviceDenied {
		t.Fatalf("denied: %q", poll.Out.Status)
	}
	req, _ = e.Access.RequestDevice(ctx, install("Fold", installA))
	must(t, e.Access.CancelDevice(ctx, req.RequestID, req.Secret))
	_, err := e.Access.ApproveDevice(ctx, e.owner, req.Code)
	wantKind(t, err, kernel.KindNotFound)

	// Asking again from the same install drops an approval not yet collected.
	req, _ = e.Access.RequestDevice(ctx, install("Fold", installA))
	if _, err := e.Access.ApproveDevice(ctx, e.owner, req.Code); err != nil {
		t.Fatal(err)
	}
	next, _ := e.Access.RequestDevice(ctx, install("Fold", installA))
	if poll := collect(t, e, req); poll.Out.Status != access.DeviceDenied {
		t.Fatalf("replaced approval: %q", poll.Out.Status)
	}
	if poll := collect(t, e, next); poll.Out.Status != access.DevicePending {
		t.Fatalf("newest request: %q", poll.Out.Status)
	}

	e.Clock.Advance(access.DeviceRequestTTL + 1)
	_, err = e.Access.ApproveDevice(ctx, e.owner, next.Code)
	wantKind(t, err, kernel.KindConflict)
	if poll := collect(t, e, next); poll.Out.Status != access.DeviceExpired {
		t.Fatalf("expired: %q", poll.Out.Status)
	}
}

// A member lets a device into their own account, never anyone else's, and
// a sign-in that came from SSO keeps SSO's limits.
func TestMemberApprovesIntoTheirOwnAccount(t *testing.T) {
	e := newSigninEnv(t)
	withSSO(t, e)
	g, _, err := ssoRound(t, e, browser(), nil, "good-code")
	must(t, err)
	e.Clock.Advance(accessdomain.SSOIdle / 2)
	mai := e.auth(t, g.Token)
	req, _ := e.Access.RequestDevice(ctx, install("Mai's phone", installA))
	dev, err := e.Access.ApproveDevice(ctx, mai, req.Code)
	if err != nil {
		t.Fatal(err)
	}
	phone := e.auth(t, collect(t, e, req).Out.Token)
	if phone.Owner != mai.Owner || phone.Role != accessdomain.RoleMember || phone.Method != access.MethodSSO {
		t.Fatalf("phone signs in as %+v", phone)
	}
	got, err := e.Store.Access().GetSigninDevice(ctx, dev.ID)
	must(t, err)
	by, err := e.Store.Access().GetSigninDevice(ctx, mai.DeviceID)
	must(t, err)
	if got.Idle != accessdomain.SSOIdle || got.ExpiresAt.After(by.ExpiresAt) || got.ApprovedBy != by.ID {
		t.Fatalf("approved device %+v outlives the SSO sign-in %+v", got, by)
	}
	if list, _ := e.sg.Devices(ctx, e.owner); len(list.Devices) != 1 {
		t.Fatalf("the owner's clients: %+v", list.Devices)
	}

	// Disabled between the approval and the collect: no sign-in.
	req, _ = e.Access.RequestDevice(ctx, install("Mai's tablet", installB))
	if _, err := e.Access.ApproveDevice(ctx, mai, req.Code); err != nil {
		t.Fatal(err)
	}
	must(t, e.Accounts.Suspend(ctx, e.owner.Owner, mai.Owner, account.SuspendInput{Suspended: true}))
	if poll := collect(t, e, req); poll.Out.Status != access.DeviceDenied {
		t.Fatalf("collected for a disabled account: %q", poll.Out.Status)
	}
}

func TestOnlyASignedInPersonApprovesInPublicMode(t *testing.T) {
	e := newSigninEnv(t)
	req, _ := e.Access.RequestDevice(ctx, install("Fold", installA))
	machine := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: e.owner.Owner, DeviceID: e.owner.DeviceID}
	noDevice := &accessdomain.Principal{Role: accessdomain.RoleOwner, Owner: e.owner.Owner}
	for _, p := range []*accessdomain.Principal{machine, noDevice, nil} {
		_, err := e.Access.ApproveDevice(ctx, p, req.Code)
		wantKind(t, err, kernel.KindForbidden)
		_, err = e.Access.LookupDevice(ctx, p, req.Code)
		wantKind(t, err, kernel.KindForbidden)
		wantKind(t, e.Access.DenyDevice(ctx, p, req.Code), kernel.KindForbidden)
	}
	// Wrong codes count against the person guessing.
	for range 10 {
		_, err := e.Access.LookupDevice(ctx, e.owner, "ZZZ-ZZZ")
		wantKind(t, err, kernel.KindNotFound)
	}
	_, err := e.Access.ApproveDevice(ctx, e.owner, req.Code)
	wantKind(t, err, kernel.KindRateLimited)
}
