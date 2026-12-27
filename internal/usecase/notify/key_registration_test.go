package notify_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

func TestKeyRequestsDoNotGoToWebPush(t *testing.T) {
	k := newKeyPush(t)
	in := k.signIn(t)
	device := notify.DeviceInput{Provider: notify.ProviderWebPush, Token: json.RawMessage(`"browser"`), Keys: true}
	if _, err := k.Notify.Register(ctx, k.owner, in, device); err != nil {
		t.Fatal(err)
	}
	n, err := k.Notify.KeyRequested(ctx, k.owner, "kr_1", []string{in})
	if err != nil || n != 0 || len(k.Push.Messages()) != 0 {
		t.Errorf("web push received %d key requests, err %v", n, err)
	}
}

func TestKeyPushChecksTheCurrentRegistrationsSignIn(t *testing.T) {
	k := newKeyPush(t)
	first, next := k.signIn(t), k.signIn(t)
	k.register(t, first, "phone", true)
	k.before.run = func() {
		k.register(t, next, "phone", true)
		if err := k.Signin.Signout(ctx, k.tokens[next]); err != nil {
			t.Fatal(err)
		}
	}
	if n, got := k.ask(t, first, next); n != 0 || got != nil {
		t.Errorf("current sign-in ended before delivery: sent %d to %v", n, got)
	}
}

// Two sign-ins allowed the computer. The phone moves to the second and the first
// ends: it still hears of the request, for the registration it has now is good.
func TestKeyPushReachesAPhoneThatMovedToAnotherSignInThatAllowed(t *testing.T) {
	k := newKeyPush(t)
	first, next := k.signIn(t), k.signIn(t)
	k.register(t, first, "phone", true)
	k.before.run = func() {
		k.register(t, next, "phone", true)
		if err := k.Signin.Signout(ctx, k.tokens[first]); err != nil {
			t.Fatal(err)
		}
	}
	if n, got := k.ask(t, first, next); n != 1 || !slices.Equal(got, []string{"phone"}) {
		t.Errorf("sent %d to %v, want the phone", n, got)
	}
}

// What the phone said since the devices were listed counts: that it shows keys
// again, what waits on its other sources, and that nobody is signed in any more.
func TestKeyPushUsesTheRowItHasNow(t *testing.T) {
	k := newKeyPush(t)
	in := k.signIn(t)
	id := k.register(t, in, "phone", true)
	k.before.run = func() {
		k.register(t, in, "phone", false)
		k.register(t, in, "phone", true)
		if err := k.svc.SetBadgeOthers(ctx, k.owner, id, 4); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := k.svc.KeyRequested(ctx, k.owner, "kr_1", []string{in}); err != nil || n != 1 || k.phones.got["phone"][0].Badge != 3+4 {
		t.Errorf("registered again, still allowed: sent %d, %v, %+v", n, err, k.phones.got)
	}
	k.phones.reached()
	all := k.signIn(t)
	k.register(t, all, "phone", true)
	k.before.run = func() { k.register(t, "", "phone", true) }
	if n, got := k.ask(t, in, all, ""); n != 0 || got != nil {
		t.Errorf("no sign-in any more: sent %d to %v", n, got)
	}
}
