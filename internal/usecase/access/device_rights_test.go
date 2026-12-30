package access_test

import (
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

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
