package notify_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

func numbered(n int) notify.DeviceInput {
	return notify.DeviceInput{Provider: "webpush", Token: json.RawMessage(fmt.Sprintf(`{"endpoint":"https://push.test/n%d"}`, n))}
}

// Each new token of one phone turns its last device off. Of those only the
// latest are kept, so registering doesn't get slower with every one.
func TestOnlyTheLatestDevicesTurnedOffAreKept(t *testing.T) {
	e, owner, _ := setup(t)
	const renewals = 150
	for i := range renewals {
		e.Clock.Advance(time.Minute)
		_, err := e.Notify.Register(ctx, owner, "si_phone", numbered(i))
		noErr(t, err)
	}
	kept := 0
	for i := range renewals {
		_, err := e.Store.Notify().GetDeviceByToken(ctx, owner, "webpush", numbered(i).Token)
		if err == nil {
			kept++
		} else if !kernel.Is(err, kernel.KindNotFound) {
			t.Fatal(err)
		}
	}
	if kept != 101 { // the one in use, and the last hundred before it
		t.Fatalf("%d devices of one phone are stored, want 101", kept)
	}
	if list, err := e.Notify.Devices(ctx, owner); err != nil || len(list.Devices) != 2 {
		t.Fatalf("active devices %+v, %v", list, err)
	}
	if _, err := e.Store.Notify().GetDeviceByToken(ctx, owner, "webpush", numbered(renewals-2).Token); err != nil {
		t.Fatalf("the device turned off last is gone: %v", err)
	}
}

// A device that was off takes a place like a new one, and replaces the one
// its sign-in registered since.
func TestADeviceTurnedOnAgainCountsLikeANewOne(t *testing.T) {
	e, owner, _ := setup(t) // one device already
	first, err := e.Notify.Register(ctx, owner, "si_phone", numbered(1))
	noErr(t, err)
	_, err = e.Notify.Register(ctx, owner, "si_phone", numbered(2))
	noErr(t, err)
	again, err := e.Notify.Register(ctx, owner, "si_phone", numbered(1))
	noErr(t, err)
	if again.DeviceID != first.DeviceID {
		t.Fatalf("the same token has a new device %s, want %s", again.DeviceID, first.DeviceID)
	}
	if list, _ := e.Notify.Devices(ctx, owner); len(list.Devices) != 2 {
		t.Fatalf("one phone is on %d times", len(list.Devices)-1)
	}
	noErr(t, e.Notify.Remove(ctx, owner, first.DeviceID))
	for i := 1; i < notify.MaxDevices; i++ {
		_, err := e.Notify.Register(ctx, owner, "", numbered(100+i))
		noErr(t, err)
	}
	if _, err := e.Notify.Register(ctx, owner, "si_phone", numbered(1)); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("device %d was turned on: %v", notify.MaxDevices+1, err)
	}
}
