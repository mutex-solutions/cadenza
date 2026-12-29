package access_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// A company sign-in, a passkey and the app keep as many Vietnamese characters
// of a name as English ones, and never half a character.
func TestNamesAtSignInAreCutByCharacters(t *testing.T) {
	t.Run("company sign-in", func(t *testing.T) {
		e := newSigninEnv(t)
		withSSO(t, e)
		name := strings.Repeat("ế", 128)
		e.sso.claims.Name = name + "ế"
		g, _, err := ssoRound(t, e, browser(), nil, "good-code")
		if err != nil {
			t.Fatal(err)
		}
		if acct, err := e.Store.Access().Account(ctx, g.Device.Account); err != nil || acct.Name != name {
			t.Fatalf("the account is called %q: %v", acct.Name, err)
		}
	})
	t.Run("passkey", func(t *testing.T) {
		e := newSigninEnv(t)
		name := strings.Repeat("ế", 64)
		start, err := e.sg.AddPasskeyStart(ctx, e.owner, name+"ế")
		if err != nil {
			t.Fatal(err)
		}
		resp, err := e.dev.Create(start.Options, origin)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.sg.AddPasskeyFinish(ctx, e.owner, access.CeremonyInput{CeremonyID: start.CeremonyID, Response: resp}); err != nil {
			t.Fatal(err)
		}
		list, err := e.sg.Passkeys(ctx, e.owner.Owner)
		if err != nil || len(list.Passkeys) != 1 || list.Passkeys[0].Name != name {
			t.Fatalf("passkeys %+v: %v", list.Passkeys, err)
		}
	})
	t.Run("app", func(t *testing.T) {
		e := newSigninEnv(t)
		name := strings.Repeat("ế", 64)
		out, err := e.sg.AppCode(ctx, e.owner, access.AppCodeInput{Challenge: access.PKCEChallenge("v"), Redirect: "cadenza://signin"})
		if err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(out.URL)
		in := access.AppTokenInput{Grant: access.GrantCode, Code: u.Query().Get("code"), Verifier: "v", DeviceName: name + "ế"}
		if _, err := e.sg.AppToken(ctx, browser(), in); err != nil {
			t.Fatal(err)
		}
		list, err := e.sg.Devices(ctx, e.owner)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range list.Devices {
			if d.Name == name {
				return
			}
		}
		t.Fatalf("no device is called by the 64 characters: %+v", list.Devices)
	})
}
