package access_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// asOwner is the server's owner on a trusted device or the console.
func asOwner(o kernel.OwnerID) *accessdomain.Principal {
	return &accessdomain.Principal{Role: accessdomain.RoleOwner, Owner: o}
}

// isClient reports whether p's request came from the device with this id,
// under the name Clients shows for it.
func isClient(p *accessdomain.Principal, id, name string) bool {
	gotID, gotName := p.Client()
	return name != "" && gotID == id && gotName == name
}

// ask is a device asking to connect under name, with no install id.
func ask(name string) access.DeviceAsk { return access.DeviceAsk{Name: name} }

func localEnv(t *testing.T) (*testkit.Env, kernel.OwnerID, string) {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key := access.NewConsoleKey()
	e.Access.EnableLocalMode(key)
	return e, owner, key
}

// A new device asks, the owner approves its code, and the device collects
// its sign-in exactly once; it is listed, and removing it signs it out.
func TestDeviceApprovalFlow(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, err := e.Access.RequestDevice(ctx, ask("  Pixel 9 (Chrome) "))
	if err != nil {
		t.Fatal(err)
	}
	pending, _ := e.Access.PendingDevices(ctx)
	if len(pending.Requests) != 1 || pending.Requests[0].Name != "Pixel 9 (Chrome)" || pending.Requests[0].Code != req.Code {
		t.Fatalf("pending: %+v", pending)
	}
	if poll, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret); err != nil || poll.Out.Status != access.DevicePending {
		t.Fatalf("poll before approval: %+v %v", poll, err)
	}
	if _, err := e.Access.PollDevice(ctx, req.RequestID, "wrong"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("wrong secret: %v", err)
	}
	dev, err := e.Access.ApproveDevice(ctx, asOwner(owner), " "+req.Code[:3]+req.Code[4:]+" ")
	if err != nil || dev.Name != "Pixel 9 (Chrome)" {
		t.Fatalf("approve: %+v %v", dev, err)
	}
	token := claimOnce(t, e, req, dev.ID)
	if p, err := e.Access.Authenticate(ctx, token); err != nil || p.Role != accessdomain.RoleOwner || p.Owner != owner || !isClient(p, dev.ID, "Pixel 9 (Chrome)") {
		t.Fatalf("device sign-in: %+v %v", p, err)
	}
	removeSignsOut(t, e, owner, dev.ID, token)
}

// The owner's open apps hear of a device when it signs in too, not only when
// it is approved: the list has it from then on.
func TestCollectingAnApprovalTellsTheOwnersApps(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, err := e.Access.RequestDevice(ctx, ask("Pixel 9"))
	if err != nil {
		t.Fatal(err)
	}
	dev, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code)
	if err != nil {
		t.Fatal(err)
	}
	before, err := e.Store.Events().ListEvents(ctx, owner, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	claimOnce(t, e, req, dev.ID)
	after, err := e.Store.Events().ListEvents(ctx, owner, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before)+1 || after[len(after)-1].Kind != eventlogdomain.EventDeviceChanged || after[len(after)-1].RefID != dev.ID {
		t.Fatalf("events after signing in: %+v, before: %+v", after, before)
	}
}

// The kind a device says it is (phone or browser) reaches the waiting list,
// the approval and the device list; anything else is unknown.
func TestDeviceKind(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, err := e.Access.RequestDevice(ctx, access.DeviceAsk{Name: "Galaxy Z Fold", Kind: access.DeviceKindPhone})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.RequestDevice(ctx, access.DeviceAsk{Name: "Odd", Kind: "toaster"}); err != nil {
		t.Fatal(err)
	}
	pending, _ := e.Access.PendingDevices(ctx)
	kinds := map[string]string{}
	for _, p := range pending.Requests {
		kinds[p.Name] = p.Kind
	}
	if kinds["Galaxy Z Fold"] != access.DeviceKindPhone || kinds["Odd"] != "" {
		t.Fatalf("pending kinds: %+v", kinds)
	}
	dev, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code)
	if err != nil || dev.Kind != access.DeviceKindPhone {
		t.Fatalf("approve: %+v %v", dev, err)
	}
	claimOnce(t, e, req, dev.ID)
	list, _ := e.Access.Devices(ctx, asOwner(owner))
	if len(list.Devices) != 1 || list.Devices[0].Kind != access.DeviceKindPhone {
		t.Fatalf("devices: %+v", list)
	}
}

// removeSignsOut lists the device, removes it and checks it is signed out.
func removeSignsOut(t *testing.T, e *testkit.Env, owner kernel.OwnerID, id, token string) {
	t.Helper()
	list, _ := e.Access.Devices(ctx, asOwner(owner))
	if len(list.Devices) != 1 || list.Devices[0].ID != id {
		t.Fatalf("devices: %+v", list)
	}
	if err := e.Access.RemoveDevice(ctx, asOwner(owner), id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.Authenticate(ctx, token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("removed device still signed in: %v", err)
	}
	if err := e.Access.RemoveDevice(ctx, asOwner(owner), id); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("second removal: %v", err)
	}
	if list, _ := e.Access.Devices(ctx, asOwner(owner)); len(list.Devices) != 0 {
		t.Fatalf("removed device listed: %+v", list)
	}
}

// claimOnce collects an approved device's sign-in, which works only once.
func claimOnce(t *testing.T, e *testkit.Env, req access.DeviceRequestOutput, deviceID string) string {
	t.Helper()
	poll, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret)
	out := poll.Out
	if err != nil || out.Status != access.DeviceApproved || out.Token == "" || poll.Cookie != out.Token || out.DeviceID != deviceID {
		t.Fatalf("poll after approval: %+v %v", poll, err)
	}
	if _, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("second claim: %v", err)
	}
	return out.Token
}

func TestDeviceDeniedAndExpired(t *testing.T) {
	e, owner, _ := localEnv(t)
	denied, _ := e.Access.RequestDevice(ctx, ask(""))
	if err := e.Access.DenyDevice(ctx, asOwner(owner), denied.Code); err != nil {
		t.Fatal(err)
	}
	if poll, _ := e.Access.PollDevice(ctx, denied.RequestID, denied.Secret); poll.Out.Status != access.DeviceDenied || poll.Cookie != "" {
		t.Fatalf("denied: %+v", poll)
	}
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), denied.Code); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("approving a denied code: %v", err)
	}
	late, _ := e.Access.RequestDevice(ctx, ask("late"))
	e.Clock.Advance(access.DeviceRequestTTL)
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), late.Code); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("approving an expired code: %v", err)
	}
	if poll, _ := e.Access.PollDevice(ctx, late.RequestID, late.Secret); poll.Out.Status != access.DeviceExpired {
		t.Fatalf("expired: %+v", poll)
	}
	if p, _ := e.Access.PendingDevices(ctx); len(p.Requests) != 0 {
		t.Fatalf("expired request listed: %+v", p)
	}
}

// The console key is the owner only in Local mode, and only the current key.
func TestConsoleKey(t *testing.T) {
	e, owner, key := localEnv(t)
	if p, err := e.Access.Authenticate(ctx, key); err != nil || p.Owner != owner || p.Role != accessdomain.RoleOwner {
		t.Fatalf("console: %+v %v", p, err)
	}
	if _, err := e.Access.Authenticate(ctx, access.NewConsoleKey()); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("another console key: %v", err)
	}
	public := testkit.New(t)
	public.Owner(t)
	if _, err := public.Access.Authenticate(ctx, key); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("console key outside Local mode: %v", err)
	}
}

// The console key and the waiting list follow the live mode, both ways.
func TestDeviceApprovalFollowsLiveMode(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key := access.NewConsoleKey()
	e.Access.EnableLocalMode(key)
	local := false
	e.Access.UseLocalMode(func() bool { return local })
	req, err := e.Access.RequestDevice(ctx, ask("x"))
	if err != nil {
		t.Fatalf("Public mode request: %v", err)
	}
	if p, _ := e.Access.PendingDevices(ctx); len(p.Requests) != 0 {
		t.Fatalf("Public mode lists nobody's requests: %+v", p)
	}
	if _, err := e.Access.Authenticate(ctx, key); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("Public mode console key: %v", err)
	}
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("Public mode approval without a signed-in device: %v", err)
	}
	local = true
	if p, _ := e.Access.PendingDevices(ctx); len(p.Requests) != 1 {
		t.Fatalf("Local mode list: %+v", p)
	}
	if p, err := e.Access.Authenticate(ctx, key); err != nil || p.Owner != owner {
		t.Fatalf("Local mode console key: %+v %v", p, err)
	}
	// Approved in Local mode, collected after the switch to Public: refused.
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code); err != nil {
		t.Fatal(err)
	}
	local = false
	if poll, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret); err != nil || poll.Out.Status != access.DeviceDenied || poll.Out.Token != "" {
		t.Fatalf("approval from the other mode: %+v %v", poll, err)
	}
}

// An approved device stays signed in for DeviceSessionTTL, then asks again.
func TestDeviceSessionExpires(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, _ := e.Access.RequestDevice(ctx, ask("tablet"))
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code); err != nil {
		t.Fatal(err)
	}
	poll, _ := e.Access.PollDevice(ctx, req.RequestID, req.Secret)
	token := poll.Out.Token
	e.Clock.Advance(access.DeviceSessionTTL - 1)
	if _, err := e.Access.Authenticate(ctx, token); err != nil {
		t.Fatalf("device session within its lifetime: %v", err)
	}
	e.Clock.Advance(1)
	if _, err := e.Access.Authenticate(ctx, token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("device session past its lifetime: %v", err)
	}
}

// install is a device asking with the id its install keeps.
func install(name, id string) access.DeviceAsk {
	return access.DeviceAsk{Name: name, InstallID: id, Kind: access.DeviceKindPhone, Where: "192.168.1.20"}
}

const (
	installA = "install-aaaaaaaaaaaaaaaa"
	installB = "install-bbbbbbbbbbbbbbbb"
)

// A phone that asks again replaces its earlier request, whatever it is named:
// the list shows one request and one code for it. Another phone of the same
// model keeps its own, and an approval the phone never collects leaves no
// device behind.
func TestDeviceRetryReplacesEarlierRequest(t *testing.T) {
	e, owner, _ := localEnv(t)
	first, err := e.Access.RequestDevice(ctx, install("SM-F971B (Cadenza app)", installA))
	if err != nil {
		t.Fatal(err)
	}
	other, _ := e.Access.RequestDevice(ctx, install("SM-F971B (Cadenza app)", installB))
	// The list is oldest first; requests made in the same instant have no order.
	e.Clock.Advance(time.Second)
	second, err := e.Access.RequestDevice(ctx, install("Fold", installA))
	if err != nil {
		t.Fatal(err)
	}
	pending, _ := e.Access.PendingDevices(ctx)
	if len(pending.Requests) != 2 || pending.Requests[0].Code != other.Code || pending.Requests[1].Code != second.Code {
		t.Fatalf("pending after retry: %+v", pending)
	}
	if got := pending.Requests[1]; got.Kind != access.DeviceKindPhone || got.Where != "192.168.1.20" || got.Name != "Fold" {
		t.Fatalf("pending request: %+v", got)
	}
	if poll, _ := e.Access.PollDevice(ctx, first.RequestID, first.Secret); poll.Out.Status != access.DeviceDenied {
		t.Fatalf("first request: %+v", poll)
	}
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), first.Code); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("approving the replaced code: %v", err)
	}
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), second.Code); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.Access.Devices(ctx, asOwner(owner)); len(list.Devices) != 0 {
		t.Fatalf("device before the phone collected its approval: %+v", list.Devices)
	}
	// Asking once more drops the approval nobody collected.
	third, _ := e.Access.RequestDevice(ctx, install("Fold", installA))
	if poll, _ := e.Access.PollDevice(ctx, second.RequestID, second.Secret); poll.Out.Status != access.DeviceDenied {
		t.Fatalf("approved request after another retry: %+v", poll)
	}
	if poll, _ := e.Access.PollDevice(ctx, third.RequestID, third.Secret); poll.Out.Status != access.DevicePending {
		t.Fatalf("newest request: %+v", poll)
	}
}

// Backing out of the wait screen cancels the request: its code can no longer
// be approved, and only the device that asked can cancel it.
func TestDeviceCancel(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, _ := e.Access.RequestDevice(ctx, install("Fold", installA))
	if err := e.Access.CancelDevice(ctx, req.RequestID, "wrong"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("cancel with a wrong secret: %v", err)
	}
	if err := e.Access.CancelDevice(ctx, "dr_none", req.Secret); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("cancel of no request: %v", err)
	}
	if err := e.Access.CancelDevice(ctx, req.RequestID, req.Secret); err != nil {
		t.Fatal(err)
	}
	if p, _ := e.Access.PendingDevices(ctx); len(p.Requests) != 0 {
		t.Fatalf("cancelled request still listed: %+v", p)
	}
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("approving a cancelled code: %v", err)
	}
	if poll, _ := e.Access.PollDevice(ctx, req.RequestID, req.Secret); poll.Out.Status != access.DeviceDenied {
		t.Fatalf("cancelled request: %+v", poll)
	}
	if err := e.Access.CancelDevice(ctx, req.RequestID, req.Secret); err != nil {
		t.Fatalf("cancelling twice: %v", err)
	}

	// Approved, then cancelled before it was collected: no device.
	req, _ = e.Access.RequestDevice(ctx, install("Fold", installA))
	if _, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.CancelDevice(ctx, req.RequestID, req.Secret); err != nil {
		t.Fatal(err)
	}
	if poll, _ := e.Access.PollDevice(ctx, req.RequestID, req.Secret); poll.Out.Status != access.DeviceDenied || poll.Out.Token != "" {
		t.Fatalf("approved then cancelled: %+v", poll)
	}
	if list, _ := e.Access.Devices(ctx, asOwner(owner)); len(list.Devices) != 0 {
		t.Fatalf("device from a cancelled request: %+v", list.Devices)
	}

	// A connected device stays connected when its old request is cancelled.
	req, _ = e.Access.RequestDevice(ctx, install("Fold", installA))
	dev, _ := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code)
	token := claimOnce(t, e, req, dev.ID)
	if err := e.Access.CancelDevice(ctx, req.RequestID, req.Secret); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.Authenticate(ctx, token); err != nil {
		t.Fatalf("connected device after a late cancel: %v", err)
	}
}

// Connecting the same install again replaces its device, so Clients shows it
// once; the old sign-in ends.
func TestDeviceReconnectReplacesItsDevice(t *testing.T) {
	e, owner, _ := localEnv(t)
	connect := func(in access.DeviceAsk) (string, string) {
		req, _ := e.Access.RequestDevice(ctx, in)
		dev, err := e.Access.ApproveDevice(ctx, asOwner(owner), req.Code)
		if err != nil {
			t.Fatal(err)
		}
		return claimOnce(t, e, req, dev.ID), dev.ID
	}
	old, _ := connect(install("Fold", installA))
	connect(install("Tablet", installB))
	connect(ask("Old browser"))
	connect(ask("Old browser"))
	token, id := connect(install("Fold", installA))
	list, _ := e.Access.Devices(ctx, asOwner(owner))
	if len(list.Devices) != 4 {
		t.Fatalf("devices after reconnecting: %+v", list.Devices)
	}
	folds := 0
	for _, d := range list.Devices {
		if d.Name == "Fold" {
			folds++
			if d.ID != id {
				t.Fatalf("the older Fold is still listed: %+v", list.Devices)
			}
		}
	}
	if folds != 1 {
		t.Fatalf("want one Fold, got %d: %+v", folds, list.Devices)
	}
	if _, err := e.Access.Authenticate(ctx, old); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("the replaced device's sign-in: %v", err)
	}
	if _, err := e.Access.Authenticate(ctx, token); err != nil {
		t.Fatalf("the new sign-in: %v", err)
	}
}

func TestDeviceRequestInput(t *testing.T) {
	e, _, _ := localEnv(t)
	for _, id := range []string{"short", strings.Repeat("x", 129)} {
		if _, err := e.Access.RequestDevice(ctx, access.DeviceAsk{InstallID: id}); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("install id %q: %v", id, err)
		}
	}
	if _, err := e.Access.RequestDevice(ctx, access.DeviceAsk{Kind: "toaster"}); err != nil {
		t.Fatal(err)
	}
	p, _ := e.Access.PendingDevices(ctx)
	if len(p.Requests) != 1 || p.Requests[0].Kind != "" || p.Requests[0].Name != "New device" {
		t.Fatalf("defaults: %+v", p)
	}
}

// Requests nobody can use any more are deleted when the next one comes.
func TestOldDeviceRequestsAreDeleted(t *testing.T) {
	e, _, _ := localEnv(t)
	old, _ := e.Access.RequestDevice(ctx, ask("old"))
	e.Clock.Advance(2*access.DeviceRequestTTL + time.Second)
	if _, err := e.Access.RequestDevice(ctx, ask("new")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.PollDevice(ctx, old.RequestID, old.Secret); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("old request: %v", err)
	}
}

// Only the owner or an admin decides in Local mode, and looking a code up
// shows the device before it is approved.
func TestLocalDeviceLookupAndWhoApproves(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, _ := e.Access.RequestDevice(ctx, install("Fold", installA))
	member := &accessdomain.Principal{Role: accessdomain.RoleMember, Owner: "o_member"}
	machine := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: owner}
	for _, p := range []*accessdomain.Principal{member, machine, nil} {
		if _, err := e.Access.ApproveDevice(ctx, p, req.Code); !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("approve as %+v: %v", p, err)
		}
		if err := e.Access.DenyDevice(ctx, p, req.Code); !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("deny as %+v: %v", p, err)
		}
		if _, err := e.Access.LookupDevice(ctx, p, req.Code); !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("lookup as %+v: %v", p, err)
		}
	}
	got, err := e.Access.LookupDevice(ctx, asOwner(owner), strings.ToLower(req.Code))
	if err != nil || got.Name != "Fold" || got.Code != req.Code || got.Kind != access.DeviceKindPhone {
		t.Fatalf("lookup: %+v %v", got, err)
	}
	if _, err := e.Access.LookupDevice(ctx, asOwner(owner), "ZZZ-ZZZ"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("lookup of no code: %v", err)
	}
}
