package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const googleIssuer = "https://accounts.google.com"

// googleAccount is Google signing in one person, whose account belongs to hd.
type googleAccount struct{ hd, nonce string }

func (g *googleAccount) AuthURL(_ context.Context, c access.SSOConfig, r access.SSORequest) (string, error) {
	g.nonce = r.Nonce
	return c.Issuer + "/auth?state=" + url.QueryEscape(r.State), nil
}

func (g *googleAccount) Exchange(context.Context, access.SSOConfig, string, string, string) (*access.SSOClaims, error) {
	return &access.SSOClaims{Issuer: googleIssuer, Subject: "g-1", Nonce: g.nonce, Email: "mai@acme.dev", EmailVerified: true, HostedDomain: g.hd}, nil
}

// The way back names the company domain of the token, escaped and cut, and
// nothing for a private account. What the address asks for doesn't count.
func TestRefusedGoogleAccountTakesItsCompanyDomainAlong(t *testing.T) {
	e := testkit.New(t)
	google := &googleAccount{}
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, SSO: google, BaseURL: "https://cadenza.test"})
	if err := e.Store.Access().SaveSigninSettings(ctx, []byte(`{"sso":{"on":true,"issuer":"`+googleIssuer+`","domains":["acme.dev"]}}`), e.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	api := testAPI(e, func(d *httpapi.Deps) { d.Signin = sg })
	const refused = "/signin?error=sso_not_company"
	for hd, want := range map[string]string{
		"":                               refused,
		"acme.org":                       refused + "&company=acme.org",
		"a.dev&error=x#y <b>\r\nSet: 1":  refused + "&company=a.dev%26error%3Dx%23y+%3Cb%3E%0D%0ASet%3A+1",
		strings.Repeat("a", 150) + ".de": refused + "&company=" + strings.Repeat("a", 100),
	} {
		google.hd = hd
		start, err := sg.SSOStart(ctx, access.Client{Binding: "this-browser"}, nil, access.SSOStartInput{})
		if err != nil {
			t.Fatal(err)
		}
		_, state, _ := strings.Cut(start.URL, "state=")
		req := httptest.NewRequest("GET", access.SSOCallbackPath+"?code=x&company=evil.example&state="+state, nil)
		req.Header.Set("Cookie", httpapi.BindingCookieName+"=this-browser")
		rec := httptest.NewRecorder()
		api.SSOCallback(rec, req)
		if loc := rec.Header().Get("Location"); rec.Code != http.StatusSeeOther || loc != want {
			t.Errorf("hosted domain %q: %d %q, want %q", hd, rec.Code, loc, want)
		}
	}
}
