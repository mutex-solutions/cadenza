package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

func deviceApprovalTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"PairingCodes":         testPairingCodes,
		"EndAnotherDevice":     testEndAnotherDevice,
		"EndOwnDevice":         testEndOwnDevice,
		"RemovedApproverChain": testRemovedApproverChain,
		"RemoveOwnLocalDevice": testRemoveOwnLocalDevice,
		"RemoveLocalChain":     testRemoveLocalChain,
		"EndAccountDevices":    testEndAccountDevices,
		"RemoveApprover":       testRemoveApprover,
		"ApprovalEnds":         testApprovalEndsWithApprover,
		"ApprovalEndRace":      testApprovalEndRace,
	}
}

func testRemoveApprover(t *testing.T, s Store) {
	a := s.Access()
	svc := access.NewService(a, kernel.NewFakeClock(t0), eventlog.NewBus(0))
	svc.UseLocalMode(func() bool { return true })
	for id, code := range map[string]string{"dv_first": "AAA-BBB", "dv_other": "BBB-CCC"} {
		must(t, a.CreateTrustedDevice(ctx, &access.TrustedDevice{ID: id, Owner: owner, CreatedAt: t0, LastSeenAt: t0}))
		must(t, a.CreateWebSession(ctx, &accessdomain.WebSession{Owner: owner, DeviceID: id, TokenHash: "fixture_" + id, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
		must(t, a.CreateDeviceRequest(ctx, &access.DeviceRequest{ID: "dr_" + id, Code: code, Status: access.DeviceRequestPending, CreatedAt: t0, ExpiresAt: t0.Add(time.Minute)}))
		p := &accessdomain.Principal{Owner: owner, Role: accessdomain.RoleOwner, WebDevice: id}
		_, err := svc.ApproveDevice(ctx, p, code)
		must(t, err)
	}
	must(t, svc.RemoveDevice(ctx, &accessdomain.Principal{Owner: owner}, "dv_first"))
	for id, want := range map[string]string{"dv_first": access.DeviceRequestCancelled, "dv_other": access.DeviceRequestApproved} {
		d, err := a.GetDeviceRequest(ctx, "dr_"+id)
		must(t, err)
		// Older servers use a nonempty approver to mean Public mode.
		if d.ApprovedBy != "" {
			t.Error("Local approval looks Public to an earlier server")
		}
		if d.Status != want {
			t.Errorf("request approved by %s: got %s, want %s", id, d.Status, want)
		}
	}
}

func addSigninDevices(t *testing.T, a access.Store, approvals map[string]string) {
	t.Helper()
	for id, by := range approvals {
		must(t, a.CreateSigninDevice(ctx, &accessdomain.Device{ID: id, Account: owner, TokenHash: "fixture_" + id, ApprovedBy: by, CreatedAt: t0, LastUsedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
	}
}

func deviceTree(t *testing.T, a access.Store) *access.Signin {
	addSigninDevices(t, a, map[string]string{"d_root": "", "d_phone": "d_root", "d_next": "d_phone", "d_other": ""})
	return access.NewSignin(access.SigninDeps{Store: a, Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0)})
}

func testEndAnotherDevice(t *testing.T, s Store) {
	a := s.Access()
	sg := deviceTree(t, a)
	// A phone that signed itself out still connects the two approvals.
	must(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_phone"}, "d_phone"))
	must(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_other"}, "d_root"))
	checkDeviceEnded(t, a, map[string]bool{"d_root": true, "d_phone": true, "d_next": true, "d_other": false})

	// The laptop cannot sign out the phone that approved it.
	addSigninDevices(t, a, map[string]string{"d_old_phone": "", "d_laptop": "d_old_phone", "d_tablet": "d_laptop", "d_watch": "d_old_phone"})
	wantEndRefused(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_laptop"}, "d_old_phone"))
	checkDeviceEnded(t, a, map[string]bool{"d_old_phone": false, "d_laptop": false, "d_tablet": false, "d_watch": false})
}

func testEndOwnDevice(t *testing.T, s Store) {
	a := s.Access()
	sg := deviceTree(t, a)
	must(t, sg.EndDevice(ctx, &accessdomain.Principal{Owner: owner, DeviceID: "d_root"}, "d_root"))
	checkDeviceEnded(t, a, map[string]bool{"d_root": true, "d_phone": false, "d_next": false, "d_other": false})
}

func checkDeviceEnded(t *testing.T, a access.Store, want map[string]bool) {
	t.Helper()
	for id, ended := range want {
		d, err := a.GetSigninDevice(ctx, id)
		must(t, err)
		if (d.EndedAt != nil) != ended {
			t.Errorf("%s: ended = %t, want %t", id, !ended, ended)
		}
	}
}

func addLocalDevices(t *testing.T, a access.Store, approvals map[string]string) {
	t.Helper()
	for id, by := range approvals {
		must(t, a.CreateTrustedDevice(ctx, &access.TrustedDevice{Owner: owner, ID: id, CreatedAt: t0, LastSeenAt: t0}))
		d := &access.DeviceRequest{ID: "dr_" + id, Owner: owner, DeviceID: id, Status: access.DeviceRequestClaimed, CreatedAt: t0, ExpiresAt: t0.Add(time.Minute)}
		must(t, a.CreateDeviceRequest(ctx, d))
		if by != "" {
			must(t, a.RecordLocalApproval(ctx, d, by))
		}
	}
}

func localTree(t *testing.T, a access.Store) {
	addLocalDevices(t, a, map[string]string{"dv_root": "", "dv_phone": "dv_root", "dv_next": "dv_phone", "dv_other": ""})
	must(t, a.DeleteDeviceRequestsBefore(ctx, t0.Add(time.Hour)))
	_, err := a.GetDeviceRequest(ctx, "dr_dv_phone")
	wantNotFound(t, err)
	waiting := &access.DeviceRequest{ID: "dr_wait", Owner: owner, DeviceID: "dv_wait", Status: access.DeviceRequestApproved, CreatedAt: t0.Add(time.Hour), ExpiresAt: t0.Add(2 * time.Hour)}
	must(t, a.CreateDeviceRequest(ctx, waiting))
	must(t, a.RecordLocalApproval(ctx, waiting, "dv_next"))
}

func testRemoveLocalChain(t *testing.T, s Store) {
	a := s.Access()
	localTree(t, a)
	svc := access.NewService(a, kernel.NewFakeClock(t0.Add(time.Hour)), eventlog.NewBus(0))
	must(t, svc.RemoveDevice(ctx, &accessdomain.Principal{Owner: owner}, "dv_root"))
	checkLocalTree(t, a, 1)

	addLocalDevices(t, a, map[string]string{"dv_laptop": "dv_other", "dv_tablet": "dv_laptop"})
	wantEndRefused(t, svc.RemoveDevice(ctx, &accessdomain.Principal{Owner: owner, WebDevice: "dv_laptop"}, "dv_other"))
	for _, id := range []string{"dv_other", "dv_laptop", "dv_tablet"} {
		d, err := a.GetTrustedDevice(ctx, id)
		must(t, err)
		if d.Removed() {
			t.Errorf("%s removed with its approver", id)
		}
	}
}

func testEndAccountDevices(t *testing.T, s Store) {
	a := s.Access()
	localTree(t, a)
	sg := access.NewSignin(access.SigninDeps{Store: a, Clock: kernel.NewFakeClock(t0.Add(time.Hour)), Pub: eventlog.NewBus(0)})
	must(t, sg.EndAll(ctx, owner))
	checkLocalTree(t, a, 0)
}

func checkLocalTree(t *testing.T, a access.Store, want int) {
	t.Helper()
	ds, err := a.ListTrustedDevices(ctx, owner)
	must(t, err)
	if len(ds) != want || want == 1 && ds[0].ID != "dv_other" {
		t.Errorf("%d devices left, want %d", len(ds), want)
	}
	d, err := a.GetDeviceRequest(ctx, "dr_wait")
	must(t, err)
	if d.Status != access.DeviceRequestCancelled {
		t.Errorf("descendant request: %s", d.Status)
	}
}

func testRemoveOwnLocalDevice(t *testing.T, s Store) {
	a := s.Access()
	localTree(t, a)
	svc := access.NewService(a, kernel.NewFakeClock(t0.Add(time.Hour)), eventlog.NewBus(0))
	here := &accessdomain.Principal{Owner: owner, WebDevice: "dv_root"}
	must(t, svc.RemoveDevice(ctx, here, here.WebDevice))
	ds, err := a.ListTrustedDevices(ctx, owner)
	must(t, err)
	if len(ds) != 3 {
		t.Errorf("after removing this browser: %d devices left, want 3", len(ds))
	}
	d, err := a.GetDeviceRequest(ctx, "dr_wait")
	must(t, err)
	if d.Status != access.DeviceRequestApproved {
		t.Errorf("other device approval: %s", d.Status)
	}
}

func testRemovedApproverChain(t *testing.T, s Store) {
	a := s.Access()
	localTree(t, a)
	svc := access.NewService(a, kernel.NewFakeClock(t0.Add(time.Hour)), eventlog.NewBus(0))
	here := &accessdomain.Principal{Owner: owner, WebDevice: "dv_phone"}
	must(t, svc.RemoveDevice(ctx, here, here.WebDevice))
	must(t, a.DeleteDeviceRequestsBefore(ctx, t0.Add(time.Hour)))
	must(t, svc.RemoveDevice(ctx, &accessdomain.Principal{Owner: owner}, "dv_root"))
	checkLocalTree(t, a, 1)
}

func wantEndRefused(t *testing.T, err error) {
	t.Helper()
	if !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("signing out another device: want forbidden, got %v", err)
	}
}
