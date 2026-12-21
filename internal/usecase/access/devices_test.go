package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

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
	req, err := e.Access.RequestDevice(ctx, "  Pixel 9 (Chrome) ", "")
	if err != nil {
		t.Fatal(err)
	}
	pending, _ := e.Access.PendingDevices(ctx)
	if len(pending.Requests) != 1 || pending.Requests[0].Name != "Pixel 9 (Chrome)" || pending.Requests[0].Code != req.Code {
		t.Fatalf("pending: %+v", pending)
	}
	if out, _, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret); err != nil || out.Status != access.DevicePending {
		t.Fatalf("poll before approval: %+v %v", out, err)
	}
	if _, _, err := e.Access.PollDevice(ctx, req.RequestID, "wrong"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("wrong secret: %v", err)
	}
	dev, err := e.Access.ApproveDevice(ctx, owner, " "+req.Code[:3]+req.Code[4:]+" ")
	if err != nil || dev.Name != "Pixel 9 (Chrome)" {
		t.Fatalf("approve: %+v %v", dev, err)
	}
	token := claimOnce(t, e, req, dev.ID)
	if p, err := e.Access.Authenticate(ctx, token); err != nil || p.Role != accessdomain.RoleOwner || p.Owner != owner {
		t.Fatalf("device sign-in: %+v %v", p, err)
	}
	removeSignsOut(t, e, owner, dev.ID, token)
}

// The kind a device says it is (phone or browser) reaches the waiting list,
// the approval and the device list; anything else is unknown.
func TestDeviceKind(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, err := e.Access.RequestDevice(ctx, "Galaxy Z Fold", access.DeviceKindPhone)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.RequestDevice(ctx, "Odd", "toaster"); err != nil {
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
	dev, err := e.Access.ApproveDevice(ctx, owner, req.Code)
	if err != nil || dev.Kind != access.DeviceKindPhone {
		t.Fatalf("approve: %+v %v", dev, err)
	}
	claimOnce(t, e, req, dev.ID)
	list, _ := e.Access.Devices(ctx, owner)
	if len(list.Devices) != 1 || list.Devices[0].Kind != access.DeviceKindPhone {
		t.Fatalf("devices: %+v", list)
	}
}

// removeSignsOut lists the device, removes it and checks it is signed out.
func removeSignsOut(t *testing.T, e *testkit.Env, owner kernel.OwnerID, id, token string) {
	t.Helper()
	list, _ := e.Access.Devices(ctx, owner)
	if len(list.Devices) != 1 || list.Devices[0].ID != id {
		t.Fatalf("devices: %+v", list)
	}
	if err := e.Access.RemoveDevice(ctx, owner, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.Authenticate(ctx, token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("removed device still signed in: %v", err)
	}
	if err := e.Access.RemoveDevice(ctx, owner, id); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("second removal: %v", err)
	}
	if list, _ := e.Access.Devices(ctx, owner); len(list.Devices) != 0 {
		t.Fatalf("removed device listed: %+v", list)
	}
}

// claimOnce collects an approved device's sign-in, which works only once.
func claimOnce(t *testing.T, e *testkit.Env, req access.DeviceRequestOutput, deviceID string) string {
	t.Helper()
	out, token, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret)
	if err != nil || out.Status != access.DeviceApproved || token == "" || out.Token != token || out.DeviceID != deviceID {
		t.Fatalf("poll after approval: %+v %v", out, err)
	}
	if _, _, err := e.Access.PollDevice(ctx, req.RequestID, req.Secret); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("second claim: %v", err)
	}
	return token
}

func TestDeviceDeniedAndExpired(t *testing.T) {
	e, owner, _ := localEnv(t)
	denied, _ := e.Access.RequestDevice(ctx, "", "")
	if err := e.Access.DenyDevice(ctx, "", denied.Code); err != nil {
		t.Fatal(err)
	}
	if out, tok, _ := e.Access.PollDevice(ctx, denied.RequestID, denied.Secret); out.Status != access.DeviceDenied || tok != "" {
		t.Fatalf("denied: %+v", out)
	}
	if _, err := e.Access.ApproveDevice(ctx, owner, denied.Code); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("approving a denied code: %v", err)
	}
	late, _ := e.Access.RequestDevice(ctx, "late", "")
	e.Clock.Advance(access.DeviceRequestTTL)
	if _, err := e.Access.ApproveDevice(ctx, owner, late.Code); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("approving an expired code: %v", err)
	}
	if out, _, _ := e.Access.PollDevice(ctx, late.RequestID, late.Secret); out.Status != access.DeviceExpired {
		t.Fatalf("expired: %+v", out)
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

// Outside Local mode nobody can ask to connect without signing in.
func TestDeviceApprovalOnlyInLocalMode(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	if _, err := e.Access.RequestDevice(ctx, "x", ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("request: %v", err)
	}
	if _, err := e.Access.ApproveDevice(ctx, owner, "AAA-AAA"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("approve: %v", err)
	}
	if _, _, err := e.Access.PollDevice(ctx, "dr_x", "s"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("poll: %v", err)
	}
}

// Device approval and the console key follow the live mode, both ways.
func TestDeviceApprovalFollowsLiveMode(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key := access.NewConsoleKey()
	e.Access.EnableLocalMode(key)
	local := false
	e.Access.UseLocalMode(func() bool { return local })
	if _, err := e.Access.RequestDevice(ctx, "x", ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("Public mode request: %v", err)
	}
	if _, err := e.Access.Authenticate(ctx, key); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("Public mode console key: %v", err)
	}
	local = true
	if _, err := e.Access.RequestDevice(ctx, "x", ""); err != nil {
		t.Fatalf("Local mode request: %v", err)
	}
	if p, err := e.Access.Authenticate(ctx, key); err != nil || p.Owner != owner {
		t.Fatalf("Local mode console key: %+v %v", p, err)
	}
	local = false
	if _, err := e.Access.RequestDevice(ctx, "x", ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("back to Public mode: %v", err)
	}
}

// An approved device stays signed in for DeviceSessionTTL, then asks again.
func TestDeviceSessionExpires(t *testing.T) {
	e, owner, _ := localEnv(t)
	req, _ := e.Access.RequestDevice(ctx, "tablet", "")
	if _, err := e.Access.ApproveDevice(ctx, owner, req.Code); err != nil {
		t.Fatal(err)
	}
	_, token, _ := e.Access.PollDevice(ctx, req.RequestID, req.Secret)
	e.Clock.Advance(access.DeviceSessionTTL - 1)
	if _, err := e.Access.Authenticate(ctx, token); err != nil {
		t.Fatalf("device session within its lifetime: %v", err)
	}
	e.Clock.Advance(1)
	if _, err := e.Access.Authenticate(ctx, token); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("device session past its lifetime: %v", err)
	}
}

// A phone that backs out and asks again replaces its earlier request, and an
// approval the phone never collects leaves no device behind.
func TestDeviceRetryReplacesEarlierRequest(t *testing.T) {
	e, owner, _ := localEnv(t)
	first, err := e.Access.RequestDevice(ctx, "SM-F971B (Cadenza app)", "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.Access.RequestDevice(ctx, "SM-F971B (Cadenza app)", "")
	if err != nil {
		t.Fatal(err)
	}
	pending, _ := e.Access.PendingDevices(ctx)
	if len(pending.Requests) != 1 || pending.Requests[0].Code != second.Code {
		t.Fatalf("pending after retry: %+v", pending)
	}
	if out, _, _ := e.Access.PollDevice(ctx, first.RequestID, first.Secret); out.Status != access.DeviceDenied {
		t.Fatalf("first request: %+v", out)
	}
	if _, err := e.Access.ApproveDevice(ctx, owner, second.Code); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.Access.Devices(ctx, owner); len(list.Devices) != 0 {
		t.Fatalf("device before the phone collected its approval: %+v", list.Devices)
	}
}
