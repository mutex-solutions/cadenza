package access_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// With the web app on its own origin (split mode), emailed links open the
// web app, while SSO still comes back to the API, which finishes it.
func TestSplitModeLinksOpenTheWebApp(t *testing.T) {
	const web, api = "https://app.cadenza.test", "https://api.cadenza.test"
	e := testkit.New(t)
	mail := &testkit.Mail{}
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: mail,
		BaseURL: api, WebURL: web, Gate: e.Accounts, Invites: e.Accounts})
	if err := e.Access.Setup(ctx, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	g, _, err := sg.PasswordLogin(ctx, browser(), "correct horse battery")
	must(t, err)
	owner, err := e.Access.Authenticate(ctx, g.Token)
	must(t, err)
	must(t, sg.SetEmail(ctx, owner.Owner, "ana@example.com"))
	if text := mail.Sent()[0].Text; !strings.Contains(text, web+access.EmailVerifyPath+"#token=") || strings.Contains(text, api) {
		t.Fatalf("verification email = %q", text)
	}
	must(t, sg.VerifyEmail(ctx, owner.Owner, verifyToken(t, mail)))
	must(t, sg.EmailLink(ctx, browser(), "ana@example.com"))
	if text := mail.Sent()[1].Text; !strings.Contains(text, web+access.EmailLinkPath+"#token=") || strings.Contains(text, api) {
		t.Fatalf("sign-in email = %q", text)
	}
	if got := sg.RedirectURI(); got != api+access.SSOCallbackPath {
		t.Fatalf("SSO redirect = %q, want the API's callback", got)
	}
}
