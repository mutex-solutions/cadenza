package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// testSigninAgain: a browser that sends one press of Sign in several times,
// also while the first is still under way, gets one device; anything else
// about the request makes it a sign-in of its own.
func testSigninAgain(t *testing.T, s Store) {
	t.Helper()
	const password, press = "correct horse battery", "0123456789abcdef01234567"
	clock := kernel.NewFakeClock(t0)
	must(t, access.NewService(s.Access(), clock, eventlog.NewBus(0)).Setup(ctx, password))
	sg := access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: clock, Pub: eventlog.NewBus(0)})
	o, err := s.Access().GetOwner(ctx)
	must(t, err)
	client := access.Client{IP: "192.0.2.1", UserAgent: "Mozilla/5.0 Chrome/140", Press: press}
	signIn := func(c access.Client) access.Grant {
		t.Helper()
		g, _, err := sg.PasswordLogin(ctx, c, password)
		must(t, err)
		return g
	}

	first := sameAnswers(t, sg, client, password)

	if _, _, err := sg.PasswordLogin(ctx, client, "another password"); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("the number of a press doesn't replace the password: %v", err)
	}
	others := map[string]access.Client{"another press": client, "another browser": client, "no number": client, "too short a number": client}
	for name, c := range others {
		switch name {
		case "another press":
			c.Press = "another-press-another-press"
		case "another browser":
			c.UserAgent = "Mozilla/5.0 Firefox/140"
		case "no number":
			c.Press = ""
		default:
			c.Press = "1234567890"
			signIn(c)
		}
		if g := signIn(c); g.Token == first.Token || g.Device.ID == first.Device.ID {
			t.Errorf("%s got the first one's session", name)
		}
	}
	devices, err := s.Access().ListSigninDevices(ctx, o.ID, clock.Now())
	must(t, err)
	if len(devices) != 1+len(others)+1 {
		t.Errorf("%d devices, want one for the first press and %d more", len(devices), len(others)+1)
	}

	clock.Advance(3 * time.Minute)
	if g := signIn(client); g.Token == first.Token {
		t.Error("the same press still leads to the first session minutes later")
	}
	fresh := client
	fresh.Press = "a-new-press-a-new-press-1"
	g := signIn(fresh)
	_, err = s.Access().EndSigninDevice(ctx, o.ID, g.Device.ID, clock.Now())
	must(t, err)
	if again := signIn(fresh); again.Token == g.Token {
		t.Error("a repeat gave back a session that was signed out")
	}
	// Another process, as after a restart, doesn't make the same token.
	restarted := access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: clock, Pub: eventlog.NewBus(0)})
	if other, _, err := restarted.PasswordLogin(ctx, client, password); err != nil || other.Token == first.Token {
		t.Errorf("after a restart: %v", err)
	}
}

// sameAnswers sends one sign-in four times at once and checks that every
// answer is the same.
func sameAnswers(t *testing.T, sg *access.Signin, client access.Client, password string) access.Grant {
	t.Helper()
	var grants [4]access.Grant
	var errs [len(grants)]error
	concurrently(len(grants), func(i int) { grants[i], _, errs[i] = sg.PasswordLogin(ctx, client, password) })
	for i, g := range grants {
		must(t, errs[i])
		if g.Token != grants[0].Token || g.Device.ID != grants[0].Device.ID || g.NeedsPasskey != grants[0].NeedsPasskey {
			t.Fatalf("answer %d is another one: %+v and %+v", i, g, grants[0])
		}
	}
	return grants[0]
}
