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
	d := &access.TrustedDevice{ID: "dv_1", Owner: owner, Name: "Pixel", Kind: "phone", InstallHash: "in_1", CreatedAt: t0, LastSeenAt: t0}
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
	if len(list) != 1 || !list[0].LastSeenAt.Equal(t0.Add(time.Minute)) || list[0].Name != "Pixel" || list[0].Kind != "phone" ||
		list[0].InstallHash != "in_1" {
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
	testDeviceCodes(t, a)
	testApprovedDeviceRequests(t, a)
}

func testDeviceRequests(t *testing.T, a access.Store) {
	r := &access.DeviceRequest{ID: "dr_1", Code: "AAA-AAA", SecretHash: "sh", Name: "Phone", Status: access.DeviceRequestPending,
		InstallHash: "in_1", Kind: access.DeviceKindPhone, Where: "192.0.2.7", CreatedAt: t0, ExpiresAt: t0.Add(10 * time.Minute)}
	must(t, a.CreateDeviceRequest(ctx, r))
	pending, err := a.ListPendingDeviceRequests(ctx, t0)
	must(t, err)
	if len(pending) != 1 || pending[0].Code != "AAA-AAA" || pending[0].Kind != access.DeviceKindPhone || pending[0].Where != "192.0.2.7" ||
		pending[0].InstallHash != "in_1" {
		t.Fatalf("pending = %+v", pending)
	}
	if later, _ := a.ListPendingDeviceRequests(ctx, t0.Add(10*time.Minute)); len(later) != 0 {
		t.Fatalf("expired request listed: %+v", later)
	}
	got, err := a.GetPendingDeviceRequestByCode(ctx, "AAA-AAA")
	must(t, err)
	got.Status, got.Owner, got.DeviceID, got.ApprovedBy = access.DeviceRequestApproved, owner, "dv_2", "d_by"
	must(t, a.UpdateDeviceRequest(ctx, got, access.DeviceRequestPending))
	if err := a.UpdateDeviceRequest(ctx, got, access.DeviceRequestPending); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("second decision: %v", err)
	}
	_, err = a.GetPendingDeviceRequestByCode(ctx, "AAA-AAA")
	wantNotFound(t, err)
	stored, err := a.GetDeviceRequest(ctx, "dr_1")
	must(t, err)
	if stored.Status != access.DeviceRequestApproved || stored.DeviceID != "dv_2" || stored.Owner != owner || stored.ApprovedBy != "d_by" {
		t.Fatalf("stored = %+v", stored)
	}

	// Cancelling an install's requests takes its pending and approved ones,
	// and leaves other installs', decided ones and those with no install.
	status := func(id string) string {
		t.Helper()
		d, err := a.GetDeviceRequest(ctx, id)
		must(t, err)
		return d.Status
	}
	add := func(id, code, install, st string, expires time.Time) {
		t.Helper()
		must(t, a.CreateDeviceRequest(ctx, &access.DeviceRequest{ID: id, Code: code, SecretHash: "sh", Name: "Phone", Status: st,
			InstallHash: install, Kind: access.DeviceKindBrowser, CreatedAt: t0, ExpiresAt: expires}))
	}
	soon := t0.Add(10 * time.Minute)
	add("dr_2", "BBB-BBB", "in_1", access.DeviceRequestPending, soon)
	add("dr_3", "CCC-CCC", "in_1", access.DeviceRequestClaimed, soon)
	add("dr_4", "DDD-DDD", "in_2", access.DeviceRequestPending, soon)
	add("dr_5", "EEE-EEE", "", access.DeviceRequestPending, t0.Add(time.Minute))
	must(t, a.CancelDeviceRequestsFrom(ctx, "in_1"))
	for id, want := range map[string]string{"dr_1": access.DeviceRequestCancelled, "dr_2": access.DeviceRequestCancelled,
		"dr_3": access.DeviceRequestClaimed, "dr_4": access.DeviceRequestPending, "dr_5": access.DeviceRequestPending} {
		if got := status(id); got != want {
			t.Fatalf("%s after cancel = %q, want %q", id, got, want)
		}
	}
	must(t, a.DeleteDeviceRequestsBefore(ctx, t0.Add(5*time.Minute)))
	_, err = a.GetDeviceRequest(ctx, "dr_5")
	wantNotFound(t, err)
	if got := status("dr_4"); got != access.DeviceRequestPending {
		t.Fatalf("a request not yet expired was deleted: %q", got)
	}
}

// testDeviceCodes runs after testDeviceRequests: a code names one live
// request, and is free again once that request is answered.
func testDeviceCodes(t *testing.T, a access.Store) {
	taken := func(code string) bool {
		t.Helper()
		got, err := a.DeviceRequestCodeTaken(ctx, code)
		must(t, err)
		return got
	}
	if !taken("DDD-DDD") || taken("CCC-CCC") || taken("ZZZ-ZZZ") {
		t.Fatal("DDD-DDD is waiting; CCC-CCC was collected and ZZZ-ZZZ never used")
	}
	req := func(id, code string) *access.DeviceRequest {
		return &access.DeviceRequest{ID: id, Code: code, SecretHash: "sh", Name: "Phone", Status: access.DeviceRequestPending,
			Kind: access.DeviceKindPhone, CreatedAt: t0, ExpiresAt: t0.Add(10 * time.Minute)}
	}
	if err := a.CreateDeviceRequest(ctx, req("dr_6", "DDD-DDD")); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a second request with a live code: %v", err)
	}
	must(t, a.CreateDeviceRequest(ctx, req("dr_7", "CCC-CCC")))
	if n, err := a.CountWaitingDeviceRequests(ctx, t0); err != nil || n != 2 {
		t.Fatalf("waiting = %d, %v; want dr_4 and dr_7", n, err)
	}
	if n, _ := a.CountWaitingDeviceRequests(ctx, t0.Add(10*time.Minute)); n != 0 {
		t.Fatalf("expired requests counted as waiting: %d", n)
	}
}

// testApprovedDeviceRequests runs after testDeviceCodes: cancelling an
// owner's approvals leaves another's and what still waits.
func testApprovedDeviceRequests(t *testing.T, a access.Store) {
	approved := func(id, code string, by kernel.OwnerID) {
		t.Helper()
		must(t, a.CreateDeviceRequest(ctx, &access.DeviceRequest{ID: id, Code: code, SecretHash: "sh", Name: "Phone",
			Status: access.DeviceRequestApproved, Owner: by, Kind: access.DeviceKindPhone, CreatedAt: t0, ExpiresAt: t0.Add(10 * time.Minute)}))
	}
	approved("dr_mine", "FFF-FFF", owner)
	approved("dr_other", "GGG-GGG", "o_other")
	must(t, a.CancelApprovedDeviceRequests(ctx, owner))
	for id, want := range map[string]string{"dr_mine": access.DeviceRequestCancelled, "dr_other": access.DeviceRequestApproved,
		"dr_3": access.DeviceRequestClaimed, "dr_4": access.DeviceRequestPending} {
		if d, err := a.GetDeviceRequest(ctx, id); err != nil || d.Status != want {
			t.Fatalf("%s after the owner's approvals were cancelled: %+v %v, want %s", id, d, err, want)
		}
	}
}
