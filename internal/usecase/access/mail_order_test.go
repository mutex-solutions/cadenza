package access_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/testkit/mailserver"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// heldMail is a mail server that takes each email only when let is closed.
type heldMail struct {
	took chan access.Mail
	let  chan struct{}
}

func (heldMail) Configured() bool { return true }

func (m heldMail) Send(_ context.Context, mail access.Mail) error {
	m.took <- mail
	<-m.let
	return nil
}

// codesByMail is sign-in over mailer while its emails are sent, on a server
// with the account me@example.com.
func codesByMail(t *testing.T, mailer access.Mailer) (ask func(binding string), stop func()) {
	t.Helper()
	e := testkit.New(t)
	must(t, e.Store.Account().CreateAccount(ctx, &account.Account{ID: "o_me", Role: account.RoleMember, Email: "me@example.com", CreatedAt: e.Clock.Now()}))
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: kernel.SystemClock{}, Pub: e.Bus, Mailer: mailer, BaseURL: origin, Gate: e.Accounts, Invites: e.Accounts})
	run, end := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		sg.RunMail(run, func(error) {})
	}()
	synctest.Wait()
	return func(binding string) {
			t.Helper()
			_, err := sg.EmailLink(ctx, access.Client{Binding: binding, IP: "203.0.113.9"}, "me@example.com", "")
			must(t, err)
		}, func() {
			end()
			<-done
		}
}

// The emails with codes for one address go out one after the other: the code
// that was asked for last arrives last. One that a newer one replaced while it
// waited isn't sent: it no longer works.
func TestCodesForOneAddressArriveInOrderAndNoneThatWasReplaced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := heldMail{took: make(chan access.Mail, 8), let: make(chan struct{})}
		ask, stop := codesByMail(t, m)
		defer stop()
		for _, binding := range []string{"browser-1", "browser-2", "browser-2"} {
			ask(binding)
			synctest.Wait()
		}
		if n := len(m.took); n != 1 {
			t.Errorf("%d emails are on their way to one address at once", n)
		}
		close(m.let)
		synctest.Wait()
		if n := len(m.took); n != 2 {
			t.Errorf("%d emails went out, want the first browser's and the second's newest", n)
		}
	})
}

// smtpCodes sends sign-in emails through a real mailer.
type smtpCodes struct{ account.Mailer }

func (m smtpCodes) Configured() bool { return m.Enabled() }

func (m smtpCodes) Send(ctx context.Context, mail access.Mail) error {
	return m.Mailer.Send(ctx, account.Mail{To: mail.To, Subject: mail.Subject, Text: mail.Text})
}

// A code meets a mail server that is away for a moment: it is tried again
// while it works, and no longer once a newer one took its place, which then
// doesn't wait for it.
func TestACodeIsTriedAgainWhileItWorks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, mailer := mailserver.New(t, func(n int) string {
			if n <= 2 {
				return "451 4.7.1 later"
			}
			return mailserver.Takes
		})
		ask, stop := codesByMail(t, smtpCodes{mailer})
		defer stop()
		ask("browser-1")
		time.Sleep(11 * time.Second) // The second try, then a longer wait.
		if n := server.Tries(); n != 2 {
			t.Errorf("%d tries after 11 seconds, want 2", n)
		}
		ask("browser-1")
		synctest.Wait()
		if got := server.Taken(); len(got) != 1 {
			t.Errorf("the newer code waits for the one it replaced: %q", got)
		}
		time.Sleep(time.Hour)
		if server.Tries() != 3 || !slices.ContainsFunc(server.Taken(), func(s string) bool { return strings.Contains(s, "sign-in code") }) {
			t.Errorf("%d tries, taken %q, want the newer code once", server.Tries(), server.Taken())
		}
	})
}

// While the mail server stays away a code is tried only as long as it works.
func TestACodeThatIsOverIsNotTriedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var last time.Duration
		server, mailer := mailserver.New(t, func(int) string {
			last = time.Since(start)
			return mailserver.Away
		})
		ask, stop := codesByMail(t, smtpCodes{mailer})
		defer stop()
		ask("browser-1")
		ask("browser-2")
		time.Sleep(time.Hour)
		if server.Tries() < 3 || last > access.EmailLinkTTL {
			t.Errorf("%d tries, the last after %v", server.Tries(), last)
		}
	})
}
