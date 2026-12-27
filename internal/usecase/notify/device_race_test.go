package notify_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// duringSend runs do while a push is on its way, then answers res.
type duringSend struct {
	do  func()
	res notify.Result
}

func (*duringSend) Provider() string { return notify.ProviderWebPush }

func (s *duringSend) Send(context.Context, json.RawMessage, notify.Message) (notify.Result, error) {
	s.do()
	return s.res, nil
}

// A device removed while a push to it is on its way stays off, and one
// renamed then keeps its new name: the push writes only when it arrived.
func TestADeviceChangedDuringAPushKeepsTheChange(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	sender := &duringSend{}
	svc := quietService(e.Store.Notify(), sender, e.Clock)
	in := notify.DeviceInput{Provider: notify.ProviderWebPush, Token: json.RawMessage(`{"endpoint":"https://push.test/1"}`), Name: "Old"}
	d, err := svc.Register(ctx, owner, "", in)
	if err != nil {
		t.Fatal(err)
	}
	devices := func() []notify.Device {
		list, err := svc.Devices(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		return list.Devices
	}
	sender.do = func() {
		in.Name = "New"
		if _, err := svc.Register(ctx, owner, "", in); err != nil {
			t.Error(err)
		}
	}
	if n, err := svc.Test(ctx, owner); n != 1 || err != nil {
		t.Fatalf("sent %d, %v", n, err)
	}
	if ds := devices(); len(ds) != 1 || ds[0].Name != "New" {
		t.Fatalf("the push undid the rename: %+v", ds)
	}
	sender.do = func() {
		if err := svc.Remove(ctx, owner, d.DeviceID); err != nil {
			t.Error(err)
		}
	}
	if _, err := svc.Test(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if ds := devices(); len(ds) != 0 {
		t.Fatalf("the removed device is on again: %+v", ds)
	}
}

// reRegistering says every earlier sign-in ended, after the device
// registered from a new one.
type reRegistering struct{ register func() }

func (s *reRegistering) SignedIn(_ context.Context, ref string) (bool, error) {
	if ref == "d_old" {
		s.register()
		return false, nil
	}
	return true, nil
}

// A device that registers from a new sign-in as a push finds its old one
// ended stays on.
func TestAnEndedSignInLeavesADeviceItNoLongerHas(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	signIns := &reRegistering{}
	svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Counter: zeroCounter{}, Clock: e.Clock, SignIns: signIns,
		Senders: []notify.Sender{&duringSend{do: func() {}}}})
	in := notify.DeviceInput{Provider: notify.ProviderWebPush, Token: json.RawMessage(`{"endpoint":"https://push.test/1"}`)}
	register := func(signIn string) {
		if _, err := svc.Register(ctx, owner, signIn, in); err != nil {
			t.Error(err)
		}
	}
	register("d_old")
	signIns.register = func() { register("d_new") }
	if _, err := svc.Test(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.Test(ctx, owner); n != 1 || err != nil {
		t.Fatalf("the device signed in again got %d pushes, %v", n, err)
	}
}

// A device's name is cut after 64 characters, never inside one: PostgreSQL
// refuses half a character.
func TestADevicesNameIsCutByCharacters(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	svc := quietService(e.Store.Notify(), &duringSend{}, e.Clock)
	name := strings.Repeat("ế", 64)
	if _, err := svc.Register(ctx, owner, "", notify.DeviceInput{Provider: notify.ProviderWebPush,
		Token: json.RawMessage(`{"endpoint":"https://push.test/1"}`), Name: name + "ế"}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.Devices(ctx, owner)
	if err != nil || len(list.Devices) != 1 || list.Devices[0].Name != name {
		t.Fatalf("devices %+v: %v", list.Devices, err)
	}
}

func TestComposedPushName(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	svc := quietService(e.Store.Notify(), &duringSend{}, e.Clock)
	if _, err := svc.Register(ctx, owner, "", notify.DeviceInput{Provider: notify.ProviderWebPush,
		Token: json.RawMessage(`{"endpoint":"https://push.test/1"}`), Name: "Thu\u0309y"}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.Devices(ctx, owner)
	if err != nil || len(list.Devices) != 1 || list.Devices[0].Name != "Thủy" {
		t.Fatalf("device name not composed: %v", err)
	}
}
