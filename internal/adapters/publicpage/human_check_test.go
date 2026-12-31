package publicpage

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// pageHuman passes the token "person" for the invite action.
type pageHuman struct{}

func (pageHuman) SiteKey() string { return "site-key" }

func (pageHuman) Check(_ context.Context, token, _, action string) error {
	if token != "person" || action != inviteAction {
		return kernel.Forbidden("not a person")
	}
	return nil
}

// With the check on, the invite page shows Turnstile's widget, its policy
// allows Turnstile and nothing else new, and accepting needs the widget's
// token; without it the page stays script-free.
func TestInviteFormHasTheHumanCheck(t *testing.T) {
	c := newAccountInvite(t, account.RoleMember)
	if strings.Contains(c.body, "cf-turnstile") {
		t.Fatal("the widget without the check on")
	}
	if strings.Contains(c.csp, "script-src") {
		t.Fatalf("a script policy without the check on: %s", c.csp)
	}
	c.pages.d.Human = pageHuman{}
	c.open(t)
	if !strings.Contains(c.body, `class="cf-turnstile" data-sitekey="site-key" data-action="invite"`) {
		t.Fatalf("no widget: %s", c.body)
	}
	// Out of sight unless it needs a click, as wide as the button, above it.
	for _, attr := range []string{`data-appearance="interaction-only"`, `data-size="flexible"`, `data-refresh-expired="auto"`} {
		if !strings.Contains(c.body, attr) {
			t.Fatalf("widget without %s: %s", attr, c.body)
		}
	}
	if strings.Index(c.body, "cf-turnstile") > strings.Index(c.body, "<button") {
		t.Fatal("the widget is below the button")
	}
	if !strings.Contains(c.csp, "script-src https://challenges.cloudflare.com") || !strings.Contains(c.csp, "frame-src https://challenges.cloudflare.com") {
		t.Fatalf("policy: %s", c.csp)
	}
	if w := c.post(c.e.BaseURL, c.csrf); w.Code != http.StatusForbidden || len(c.e.SigninMail.Sent()) != 0 {
		t.Fatalf("accept without the token: %d", w.Code)
	}
	if w := c.postWith(c.e.BaseURL, c.csrf, "person"); w.Code != http.StatusSeeOther || len(c.e.SigninMail.Sent()) != 1 {
		t.Fatalf("accept with the token: %d %s", w.Code, w.Body.String())
	}
}
