package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// Newcomers get an account by signing in with open sign-up and an emailed code,
// or with company SSO; an invite-only or Local server makes them none.
func TestNewcomersCanJoin(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	local := false
	server := func(open bool, mailer access.Mailer) *access.Signin {
		return access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: mailer, SSO: &fakeSSO{},
			BaseURL: e.BaseURL, OpenSignup: open, Local: func() bool { return local }})
	}
	check := func(what string, sg *access.Signin, want bool) {
		t.Helper()
		if got, err := sg.NewcomersCanJoin(t.Context()); err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", what, got, err, want)
		}
	}
	check("invite only", server(false, e.SigninMail), false)
	check("open sign-up", server(true, e.SigninMail), true)
	check("open sign-up without email", server(true, nil), false)
	must(t, e.Store.Access().SaveSigninSettings(t.Context(), []byte(`{"passkey":true,"email_link":false}`), e.Clock.Now()))
	check("open sign-up, email codes off", server(true, e.SigninMail), false)
	must(t, e.Store.Access().SaveSigninSettings(t.Context(), []byte(`{"passkey":true,"email_link":true,"sso":{"on":true}}`), e.Clock.Now()))
	check("company SSO", server(false, e.SigninMail), true)
	local = true
	check("Local mode", server(true, e.SigninMail), false)
}
