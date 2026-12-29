package access_test

import (
	"net/url"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// What signs the owner out everywhere also ends the sign-ins that were
// started and not finished; one started afterwards works.
func TestSigningTheOwnerOutEndsStartedSignins(t *testing.T) {
	for name, signOut := range map[string]func(*signinEnv) error{
		"password reset": func(e *signinEnv) error { return e.Access.ResetPassword(ctx, "new owner password") },
		"passkeys removed": func(e *signinEnv) error {
			_, err := e.sg.RemoveOwnerPasskeys(ctx)
			return err
		},
	} {
		t.Run(name+", emailed code", func(t *testing.T) {
			e := codeEnv(t)
			attempt, code := e.ask(t, browser())
			must(t, signOut(e))
			_, err := e.sg.EmailCodeSignin(ctx, browser(), attempt, code)
			wantKind(t, err, kernel.KindUnauthorized)
			attempt, code = e.ask(t, browser())
			_, err = e.sg.EmailCodeSignin(ctx, browser(), attempt, code)
			must(t, err)
		})
		t.Run(name+", emailed link", func(t *testing.T) {
			e := codeEnv(t)
			e.ask(t, browser())
			link := linkToken(t, e.SigninMail)
			must(t, signOut(e))
			_, err := e.sg.EmailLinkFinish(ctx, browser(), link)
			wantKind(t, err, kernel.KindUnauthorized)
		})
		t.Run(name+", company sign-in", func(t *testing.T) {
			e := newSigninEnv(t)
			withSSO(t, e)
			_, _, err := ssoRound(t, e, browser(), e.owner, "good-code")
			must(t, err)
			out, err := e.sg.SSOStart(ctx, browser(), nil, access.SSOStartInput{Return: "/"})
			must(t, err)
			u, _ := url.Parse(out.URL)
			e.sso.claims.Nonce = e.sso.lastReq.Nonce
			must(t, signOut(e))
			_, _, err = e.sg.SSOFinish(ctx, browser(), u.Query().Get("state"), "good-code")
			wantKind(t, err, kernel.KindUnauthorized)
			e.sso.claims.Nonce = ""
			_, _, err = ssoRound(t, e, browser(), nil, "good-code")
			must(t, err)
		})
	}
}
