package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// appTreeTests end a sign-in with apps below it: they go with it, and so does
// what they approved. The device that asks stays, with what hangs on it.
func appTreeTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"AppTreeBrowser":     testAppTreeBrowser,
		"AppTreeOwnBrowser":  testAppTreeOwnBrowser,
		"AppTreeLocal":       testAppTreeLocal,
		"AppTreeAsks":        testAppTreeAsks,
		"AppTreeAsksBelow":   testAppTreeAsksBelow,
		"AppTreeAsksLocal":   testAppTreeAsksLocal,
		"AppTreeAsksTooLate": testAppTreeAsksTooLate,
	}
}

// d_root approved d_phone, which approved d_next. d_app was signed in from
// d_root and approved d_tablet and d_late's request. An older server let d_next
// sign an app in.
func appTree(t *testing.T, a access.Store) *access.Signin {
	sg := deviceTree(t, a)
	addApp(t, a, owner, "d_app", "d_root")
	addApp(t, a, owner, "d_old_app", "d_next")
	addSigninDevices(t, a, map[string]string{"d_tablet": "d_app", "d_watch": "d_old_app"})
	must(t, a.CreateDeviceRequest(ctx, &access.DeviceRequest{ID: "dr_late", Code: "AAA-BBB", Owner: owner, DeviceID: "d_late", ApprovedBy: "d_app",
		Status: access.DeviceRequestApproved, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
	return sg
}

func appDevices(a access.Store) *access.Service {
	return access.NewService(a, kernel.NewFakeClock(t0), eventlog.NewBus(0))
}

// checkSignedIn asks as every request does: a parent that ended counts too.
func checkSignedIn(t *testing.T, a access.Store, want map[string]bool) {
	t.Helper()
	for id, in := range want {
		if got, err := appDevices(a).SignedIn(ctx, id); err != nil || got != in {
			t.Errorf("%s: signed in = %t, %v, want %t", id, got, err, in)
		}
	}
}

func testAppTreeBrowser(t *testing.T, s Store) {
	a := s.Access()
	must(t, appTree(t, a).EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_other"}, "d_root"))
	checkDeviceEnded(t, a, map[string]bool{"d_root": true, "d_phone": true, "d_next": true, "d_app": true, "d_tablet": true, "d_old_app": true, "d_watch": true, "d_other": false})
	d, err := a.GetDeviceRequest(ctx, "dr_late")
	must(t, err)
	if d.Status != access.DeviceRequestCancelled {
		t.Errorf("what the app approved last is %s", d.Status)
	}
}

// Signing itself out, a browser leaves the devices that were approved, and
// takes its app.
func testAppTreeOwnBrowser(t *testing.T, s Store) {
	a := s.Access()
	must(t, appTree(t, a).EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_root"}, "d_root"))
	checkSignedIn(t, a, map[string]bool{"d_root": false, "d_app": false, "d_phone": true, "d_next": true, "d_tablet": true, "d_other": true})
}

func testAppTreeAsks(t *testing.T, s Store) {
	a := s.Access()
	must(t, appTree(t, a).EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_app"}, "d_root"))
	checkSignedIn(t, a, map[string]bool{"d_root": false, "d_phone": false, "d_next": false, "d_old_app": false, "d_watch": false, "d_app": true, "d_tablet": true})
}

// An app of a code-approved device cannot sign out an earlier approver.
func testAppTreeAsksBelow(t *testing.T, s Store) {
	a := s.Access()
	wantEndRefused(t, appTree(t, a).EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_old_app"}, "d_root"))
	checkSignedIn(t, a, map[string]bool{"d_root": true, "d_phone": true, "d_next": true, "d_app": true, "d_tablet": true, "d_old_app": true, "d_watch": true})
}

// localAppTree is a Local device with two apps signed in from it. Each
// approved a device.
func localAppTree(t *testing.T, a access.Store) {
	addLocalDevices(t, a, map[string]string{"dv_root": ""})
	must(t, a.CreateWebSession(ctx, &accessdomain.WebSession{Owner: owner, DeviceID: "dv_root", TokenHash: "fixture_" + "dv_root", CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
	addApp(t, a, owner, "d_app", accessdomain.ParentWebSession+"fixture_dv_root")
	addApp(t, a, owner, "d_second", accessdomain.ParentWebSession+"fixture_dv_root")
	addSigninDevices(t, a, map[string]string{"d_tablet": "d_app", "d_watch": "d_second", "d_other": ""})
}

func testAppTreeLocal(t *testing.T, s Store) {
	a := s.Access()
	localAppTree(t, a)
	must(t, appDevices(a).RemoveDevice(ctx, &accessdomain.Principal{Owner: owner}, "dv_root"))
	checkDeviceEnded(t, a, map[string]bool{"d_app": true, "d_second": true, "d_tablet": true, "d_watch": true, "d_other": false})
	wantNotFound(t, appDevices(a).RemoveDevice(ctx, &accessdomain.Principal{Owner: owner}, "dv_root"))
}

func testAppTreeAsksLocal(t *testing.T, s Store) {
	a := s.Access()
	localAppTree(t, a)
	wantEndRefused(t, appDevices(a).RemoveDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_app"}, "dv_root"))
	checkSignedIn(t, a, map[string]bool{"d_app": true, "d_tablet": true, "d_second": true, "d_watch": true, "d_other": true})
}

// The app's browser was signed out while the app asked: asking doesn't bring
// the app back.
func testAppTreeAsksTooLate(t *testing.T, s Store) {
	a := s.Access()
	sg := appTree(t, a)
	must(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_next"}, "d_next"))
	wantEndRefused(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_old_app"}, "d_root"))
	checkSignedIn(t, a, map[string]bool{"d_old_app": false})
}
