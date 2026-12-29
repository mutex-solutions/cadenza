package account_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// An account's name can come from a company sign-in. One that a mail program
// would turn into a link stays out of the invite; the verified address says
// who invites instead.
func TestAnInviteEmailNeverCarriesANameThatBecomesALink(t *testing.T) {
	for name, want := range map[string]string{
		"https://login.example": "ada@acme.dev invited you",
		"login.example/now":     "ada@acme.dev invited you",
		"Ada Lovelace":          "Ada Lovelace invited you",
	} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			e.Public(t)
			ada, err := e.Accounts.Create(ctx, account.NewAccount{Email: "ada@acme.dev", Name: name, Role: account.RoleAdmin})
			must(t, err)
			_, err = e.Accounts.Invite(ctx, ada.ID, account.InviteInput{Email: "new@acme.dev"})
			must(t, err)
			m := e.Mail.Last()
			if !strings.HasPrefix(m.Subject, want) || !strings.HasPrefix(m.Text, want) {
				t.Fatalf("the email says %q: %q", m.Subject, m.Text)
			}
		})
	}
}
