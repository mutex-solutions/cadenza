package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// testDevices: trusted devices and their requests (Local mode).
func testDevices(t *testing.T, s Store) {
	a := s.Access()
	d := &access.TrustedDevice{ID: "dv_1", Owner: owner, Name: "Pixel", Kind: "phone", CreatedAt: t0, LastSeenAt: t0}
	must(t, a.CreateTrustedDevice(ctx, d))
	must(t, a.CreateWebSession(ctx, &accessdomain.WebSession{TokenHash: "dt1", Owner: owner, DeviceID: "dv_1", CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
	ws, err := a.GetWebSession(ctx, "dt1")
	must(t, err)
	if ws.DeviceID != "dv_1" {
		t.Fatalf("web session device = %q", ws.DeviceID)
	}
	must(t, a.TouchTrustedDevice(ctx, "dv_1", t0.Add(time.Minute)))
	list, err := a.ListTrustedDevices(ctx, owner)
	must(t, err)
	if len(list) != 1 || !list[0].LastSeenAt.Equal(t0.Add(time.Minute)) || list[0].Name != "Pixel" || list[0].Kind != "phone" {
		t.Fatalf("devices = %+v", list)
	}
	must(t, a.RemoveTrustedDevice(ctx, owner, "dv_1", t0.Add(2*time.Minute)))
	_, err = a.GetWebSession(ctx, "dt1")
	wantNotFound(t, err)
	wantNotFound(t, a.RemoveTrustedDevice(ctx, owner, "dv_1", t0))
	must(t, a.TouchTrustedDevice(ctx, "dv_1", t0.Add(time.Hour)))
	got, err := a.GetTrustedDevice(ctx, "dv_1")
	must(t, err)
	if !got.Removed() || !got.LastSeenAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("a touch after removal changed the device: %+v", got)
	}
	if list, _ := a.ListTrustedDevices(ctx, owner); len(list) != 0 {
		t.Fatalf("removed device listed: %+v", list)
	}
	testDeviceRequests(t, a)
}

func testDeviceRequests(t *testing.T, a access.Store) {
	r := &access.DeviceRequest{ID: "dr_1", Code: "AAA-AAA", SecretHash: "sh", Name: "Phone", Status: access.DeviceRequestPending,
		CreatedAt: t0, ExpiresAt: t0.Add(10 * time.Minute)}
	must(t, a.CreateDeviceRequest(ctx, r))
	pending, err := a.ListPendingDeviceRequests(ctx, t0)
	must(t, err)
	if len(pending) != 1 || pending[0].Code != "AAA-AAA" {
		t.Fatalf("pending = %+v", pending)
	}
	if later, _ := a.ListPendingDeviceRequests(ctx, t0.Add(10*time.Minute)); len(later) != 0 {
		t.Fatalf("expired request listed: %+v", later)
	}
	got, err := a.GetPendingDeviceRequestByCode(ctx, "AAA-AAA")
	must(t, err)
	got.Status, got.Owner, got.DeviceID = access.DeviceRequestApproved, owner, "dv_2"
	must(t, a.UpdateDeviceRequest(ctx, got, access.DeviceRequestPending))
	if err := a.UpdateDeviceRequest(ctx, got, access.DeviceRequestPending); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("second decision: %v", err)
	}
	_, err = a.GetPendingDeviceRequestByCode(ctx, "AAA-AAA")
	wantNotFound(t, err)
	stored, err := a.GetDeviceRequest(ctx, "dr_1")
	must(t, err)
	if stored.Status != access.DeviceRequestApproved || stored.DeviceID != "dv_2" || stored.Owner != owner {
		t.Fatalf("stored = %+v", stored)
	}
}
