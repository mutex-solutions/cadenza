package notify_test

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

func TestPushStopsWhenTheSignInEnds(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	tok, err := e.SignIn(owner)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.Access.Authenticate(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Notify.Register(ctx, owner, p.SignIn(), notify.DeviceInput{Provider: "webpush",
		Token: json.RawMessage(`{"endpoint":"https://push.test/phone"}`), Name: "Phone"}); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.Notify.Test(ctx, owner); n != 1 {
		t.Fatalf("signed in, the device gets notifications: %d", n)
	}
	if err := e.Signin.Signout(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.Notify.Test(ctx, owner); n != 0 {
		t.Fatalf("signed out, the device still got %d notifications", n)
	}
	if list, _ := e.Notify.Devices(ctx, owner); len(list.Devices) != 0 {
		t.Fatalf("the device is turned off: %+v", list)
	}
}
