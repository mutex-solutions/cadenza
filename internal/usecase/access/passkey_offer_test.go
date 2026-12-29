// Tests for when the apps offer an account its first passkey.
package access_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// The offer comes only where a passkey could sign the account in and this
// sign-in may add one.
func TestPasskeyIsOfferedOnlyWhereItCanBeAdded(t *testing.T) {
	e := newSigninEnv(t)
	offered := func(p *accessdomain.Principal) bool {
		t.Helper()
		me, err := e.sg.Me(ctx, p)
		must(t, err)
		return me.NeedsPasskey
	}
	if !offered(e.owner) {
		t.Fatal("a fresh sign-in without a passkey gets no offer")
	}

	withSSO(t, e)
	g, _, err := ssoRound(t, e, browser(), nil, "good-code")
	must(t, err)
	member := e.auth(t, g.Token)
	if !offered(member) {
		t.Fatal("a member who may use a passkey gets no offer")
	}
	st, err := e.sg.Settings(ctx)
	must(t, err)
	st.SSO.Only = true
	_, err = e.sg.SetSettings(ctx, e.owner, st)
	must(t, err)
	if offered(member) {
		t.Fatal("with SSO only a member is offered a passkey that can't sign in")
	}
	if !offered(e.owner) {
		t.Fatal("with SSO only the owner still signs in with a passkey, so it is offered")
	}

	e.Clock.Advance(11 * time.Minute)
	if offered(e.owner) {
		t.Fatal("an older sign-in is offered a passkey it may not add")
	}
}

func TestPasskeyIsNotOfferedInLocalMode(t *testing.T) {
	e := newSigninEnv(t)
	pk, err := webauthn.New(webauthn.Config{RPID: "cadenza.test", RPName: "Cadenza", Origins: []string{origin}})
	must(t, err)
	local := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Passkeys: pk, BaseURL: origin,
		Local: func() bool { return true }})
	me, err := local.Me(ctx, e.owner)
	must(t, err)
	if me.NeedsPasskey {
		t.Fatal("a Local server offers a passkey, which would end the password sign-in")
	}
}
