package access_test

import (
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// person is owner at the server's own computer: no device, every right.
func person(owner kernel.OwnerID) *accessdomain.Principal {
	return &accessdomain.Principal{Owner: owner}
}

func TestCodeDeviceEndsOnlyItsOwnApprovals(t *testing.T) {
	e := newSigninEnv(t)
	phone := e.auth(t, approvePhone(t, e).Token)
	const fix = "sign in here with a passkey or an emailed code, or do it from another device"
	wantEndFix(t, e.sg.EndDevice(ctx, phone, e.owner.DeviceID), fix)
	wantEndFix(t, e.sg.EndOtherDevices(ctx, phone), fix)
	req, err := e.Access.RequestDevice(ctx, install("Tablet", installB))
	must(t, err)
	_, err = e.Access.ApproveDevice(ctx, phone, req.Code)
	must(t, err)
	tablet := e.auth(t, collect(t, e, req).Out.Token)
	list, err := e.sg.Devices(ctx, phone)
	must(t, err)
	if !list.EndOthersRefused || len(list.Devices) != 3 {
		t.Fatalf("devices: %+v", list)
	}
	for _, d := range list.Devices {
		if d.EndRefused != (d.ID == e.owner.DeviceID) {
			t.Errorf("wrong sign-out choice: %+v", d)
		}
	}
	must(t, e.sg.EndDevice(ctx, phone, tablet.DeviceID))
	must(t, e.sg.EndDevice(ctx, phone, phone.DeviceID))
}

func TestLocalCodeDeviceEndsOnlyItsOwnApprovals(t *testing.T) {
	e, owner, _ := localEnv(t)
	root, token := connects(t, e, owner, "Browser")
	phone := asDevice(t, e, connectsAs(t, e, asDevice(t, e, token), ask("Phone")))
	wantEndFix(t, e.Access.RemoveDevice(ctx, phone, root), "do it from the server's own computer")
	tablet := asDevice(t, e, connectsAs(t, e, phone, ask("Tablet")))
	list, err := e.Access.Devices(ctx, phone)
	must(t, err)
	if len(list.Devices) != 3 {
		t.Fatalf("devices: %+v", list)
	}
	for _, d := range list.Devices {
		if d.EndRefused != (d.ID == root) {
			t.Errorf("wrong sign-out choice: %+v", d)
		}
	}
	must(t, e.Access.RemoveDevice(ctx, phone, tablet.WebDevice))
	must(t, e.Access.RemoveDevice(ctx, phone, phone.WebDevice))
}

func wantEndFix(t *testing.T, err error, fix string) {
	t.Helper()
	var e *kernel.Error
	if !errors.As(err, &e) || e.Kind != kernel.KindForbidden || e.Fix != fix {
		t.Fatalf("want forbidden with %q, got %v", fix, err)
	}
}

// A computer from before its approver was kept is nobody's: only a sign-in of
// the person themself changes it, and one that ended meanwhile changes nothing.
func TestCodeDeviceLeavesAComputerOfNobodyAlone(t *testing.T) {
	e := newSigninEnv(t)
	phone := e.auth(t, approvePhone(t, e).Token)
	old := pairMachine(t, e.Env, nil)
	const fix = "sign in here with a passkey or an emailed code, or do it from another device"
	wantEndFix(t, e.Access.RenameMachine(ctx, phone, old, "mine"), fix)
	wantEndFix(t, e.Access.RemoveMachineAs(ctx, phone, old), fix)
	must(t, e.Access.RenameMachine(ctx, e.owner, old, "desk"))

	own := pairMachine(t, e.Env, phone)
	must(t, e.sg.EndDevice(ctx, e.owner, phone.DeviceID))
	wantKind(t, e.Access.RemoveMachineAs(ctx, phone, own), kernel.KindUnauthorized)
	must(t, e.Access.RemoveMachineAs(ctx, e.owner, own))
	must(t, e.Access.RemoveMachineAs(ctx, e.owner, old))
}

// pairMachine pairs a computer from by's device, or with no approver kept.
func pairMachine(t *testing.T, e *testkit.Env, by *accessdomain.Principal) string {
	t.Helper()
	start, err := e.Access.PairStart(ctx, "box", access.PairOrigin{})
	must(t, err)
	var out access.PairApproveOutput
	if by != nil {
		out, err = e.Access.PairApproveAs(ctx, by, start.Code, "")
	} else {
		owner, oerr := e.Store.Access().GetOwner(ctx)
		must(t, oerr)
		out, err = e.Access.PairApprove(ctx, owner.ID, start.Code, "")
	}
	must(t, err)
	return out.MachineID
}
