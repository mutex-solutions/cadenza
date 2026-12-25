package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// ended counts the events that tell the owner's apps to read the list of
// devices again after a sign-out.
func (e *signinEnv) ended(t *testing.T) (n int) {
	t.Helper()
	evs, err := e.Store.Events().ListEvents(ctx, e.owner.Owner, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		if ev.Kind == eventlogdomain.EventDeviceChanged {
			n++
		}
	}
	return n
}

// Every way a device is signed out tells the account's other apps, once.
func TestASignOutTellsTheOtherApps(t *testing.T) {
	e := newSigninEnv(t)
	e.addPasskey(t)
	signIn := func(old string) access.Grant {
		t.Helper()
		c := browser()
		c.OldToken = old
		g, err := e.passkeyLogin(t, c)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	g := signIn("")
	before := e.ended(t)
	steps := []struct {
		name string
		do   func() error
		want int
	}{
		{"sign out one device", func() error { return e.sg.EndDevice(ctx, e.owner, g.Device.ID) }, 1},
		{"sign it out again", func() error { return e.sg.EndDevice(ctx, e.owner, g.Device.ID) }, 0},
		{"sign out here", func() error { return e.sg.Signout(ctx, signIn("").Token) }, 1},
		{"sign in again in the same browser", func() error { signIn(signIn("").Token); return nil }, 1},
		{"sign out everywhere else", func() error { return e.sg.EndOtherDevices(ctx, e.owner) }, 1},
		{"nobody else left", func() error { return e.sg.EndOtherDevices(ctx, e.owner) }, 0},
	}
	for _, s := range steps {
		if err := s.do(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		now := e.ended(t)
		if now-before != s.want {
			t.Errorf("%s: told %d times, want %d", s.name, now-before, s.want)
		}
		before = now
	}
}
