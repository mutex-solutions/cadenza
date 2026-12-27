package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Where nobody new gets an account by signing in, no email promises a sign-up:
// each says what somebody new needs first.
func TestInviteEmailsPromiseNoSignUpWhereItIsClosed(t *testing.T) {
	f := setup(t)
	f.SignupClosed = true
	check := func(what string) {
		t.Helper()
		text := f.Mail.Last().Text
		if strings.Contains(strings.ToLower(text), "sign up") || !strings.Contains(text, "Sign in with this email to") ||
			!strings.Contains(text, "New here? You need an account on this server first. Ask its admin to invite you.") {
			t.Errorf("%s: %s", what, text)
		}
	}
	f.send(t, "new1@acme.dev")
	check("a copy")
	out := f.Mail.Last().Text
	if !strings.Contains(out, "/invites/cz_in_") || !strings.Contains(out, "The invitation expires on "+f.Clock.Now().UTC().AddDate(0, 0, 14).Format("2 January 2006 UTC")+".") {
		t.Errorf("want the invitation link and exact expiry: %s", out)
	}
	give := func(to string) string {
		_, err := f.Sharing.Give(ctx, library.Caller{Account: f.ana}, f.artifact, sharing.GiveInput{To: to, Role: librarydomain.RoleView})
		must(t, err)
		f.Sharing.FinishMail()
		check(to)
		text := f.Mail.Last().Text
		return strings.ReplaceAll(text, tokenIn(t, text), "")
	}
	// The same words for an address with an account and one without.
	if with, without := give("bao@example.com"), give("new2@acme.dev"); with != without {
		t.Errorf("the email tells who has an account:\n%s\n%s", with, without)
	}
}
