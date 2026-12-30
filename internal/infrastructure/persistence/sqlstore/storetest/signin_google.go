package storetest

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// google is Google signing in one person, whose account belongs to hd.
type google struct{ company }

func (g *google) Exchange(context.Context, access.SSOConfig, string, string, string) (*access.SSOClaims, error) {
	return &access.SSOClaims{Issuer: "accounts.google.com", Subject: "g-1", Nonce: g.nonce, Email: "gia@acme.dev", EmailVerified: true,
		HostedDomain: g.hd}, nil
}

// testGoogleCompanySignIn: a refused Google account leaves no row behind, and
// one that joined earlier keeps its account and its connection.
func testGoogleCompanySignIn(t *testing.T, a access.Store) {
	t.Helper()
	const issuer = "https://accounts.google.com"
	provider := &google{}
	s := access.NewSignin(access.SigninDeps{Store: a, Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0), SSO: provider, BaseURL: "https://cadenza.test"})
	c := access.Client{IP: "203.0.113.7", Binding: "cookie-g"}
	must(t, a.SaveSigninSettings(ctx, []byte(`{"sso":{"on":true,"issuer":"`+issuer+`","domains":["acme.dev"]}}`), t0))
	signIn := func(hd string) (access.Grant, error) {
		provider.hd = hd
		out, err := s.SSOStart(ctx, c, nil, access.SSOStartInput{})
		must(t, err)
		_, state, _ := strings.Cut(out.URL, "state=")
		g, _, err := s.SSOFinish(ctx, c, state, "code")
		return g, err
	}
	if _, err := signIn(""); !kernel.HasReason(err, kernel.ReasonSSONotCompany) {
		t.Fatalf("a private Google account: %v", err)
	}
	if _, err := a.SSOAccount(ctx, issuer, "g-1"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a refused account was kept: %v", err)
	}
	joined, err := signIn("acme.dev")
	must(t, err)
	if _, err := signIn("other.dev"); !kernel.HasReason(err, kernel.ReasonSSONotCompany) {
		t.Fatalf("joined earlier, now another company's: %v", err)
	}
	if id, err := a.SSOAccount(ctx, issuer, "g-1"); err != nil || id != joined.Device.Account {
		t.Fatalf("the connection: %s %v", id, err)
	}
	if acct, err := a.Account(ctx, joined.Device.Account); err != nil || acct.Email != "gia@acme.dev" {
		t.Fatalf("the account: %+v %v", acct, err)
	}
	must(t, a.SaveSigninSettings(ctx, []byte(`{}`), t0))
}
