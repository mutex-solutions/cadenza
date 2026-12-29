package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// testSignOutElsewhere: signing out everywhere else from a browser ends the
// account's devices approved in Local mode, in Public mode as in Local mode.
// The browser and another account's device stay.
func testSignOutElsewhere(t *testing.T, s Store) {
	t.Helper()
	a, clock := s.Access(), kernel.NewFakeClock(t0)
	svc := access.NewService(a, clock, eventlog.NewBus(0))
	must(t, svc.Setup(ctx, "correct horse battery"))
	o, err := a.GetOwner(ctx)
	must(t, err)
	must(t, a.CreateSigninAccount(ctx, &access.Account{ID: "o_2", Email: "you@example.com", Role: access.AccountMember, CreatedAt: t0}))
	approved := func(id string, account kernel.OwnerID) string {
		t.Helper()
		token := kernel.NewSecret(accessdomain.PrefixWebSession)
		must(t, a.CreateTrustedDevice(ctx, &access.TrustedDevice{ID: id, Owner: account, Name: "Phone", CreatedAt: t0, LastSeenAt: t0}))
		must(t, a.CreateWebSession(ctx, &accessdomain.WebSession{TokenHash: kernel.HashSecret(token), Owner: account, DeviceID: id,
			CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
		return token
	}
	theirs := approved("dv_theirs", "o_2")
	for name, local := range map[string]bool{"Local": true, "Public": false} {
		sg := access.NewSignin(access.SigninDeps{Store: a, Clock: clock, Pub: eventlog.NewBus(0), Local: func() bool { return local }})
		phone, tablet := approved("dv_phone_"+name, o.ID), approved("dv_tablet_"+name, o.ID)
		in, _, err := sg.PasswordLogin(ctx, access.Client{IP: "127.0.0.1", Loopback: true, Home: true}, "correct horse battery")
		must(t, err)
		browser, err := svc.Authenticate(ctx, in.Token)
		must(t, err)
		must(t, sg.EndOtherDevices(ctx, browser))
		for _, token := range []string{phone, tablet} {
			if _, err := svc.Authenticate(ctx, token); !kernel.Is(err, kernel.KindUnauthorized) {
				t.Errorf("%s mode: an approved device after signing out everywhere else: %v", name, err)
			}
		}
		for who, token := range map[string]string{"the browser that asked": in.Token, "another account's device": theirs} {
			if _, err := svc.Authenticate(ctx, token); err != nil {
				t.Errorf("%s mode: %s: %v", name, who, err)
			}
		}
	}
}
