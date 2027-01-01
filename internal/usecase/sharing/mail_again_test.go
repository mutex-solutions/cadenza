package sharing

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/mailserver"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// sharesByMail is a service whose emails go to a mail server that does what
// does says; send shares something by email.
func sharesByMail(t *testing.T, does func(n int) string) (s *Service, server *mailserver.Server, send func(to, subject string), logs *bytes.Buffer) {
	t.Helper()
	server, mailer := mailserver.New(t, does)
	logs = &bytes.Buffer{}
	s = NewService(Deps{Mailer: mailer, Log: slog.New(slog.NewTextHandler(logs, nil))})
	return s, server, func(to, subject string) {
		s.mailTo(t.Context(), delivered{mail: &sharedEmail{Mail: account.Mail{To: to, Subject: subject, Text: "made-up"}}})
	}, logs
}

// A mail server that is away for some minutes still gets every email, those
// to one address in their order, and each of them once.
func TestEmailsWaitForAMailServerThatIsAwayForAMoment(t *testing.T) {
	for _, does := range []string{mailserver.Away, mailserver.Cuts, "451 4.7.1 later", "421 4.3.2 closing"} {
		synctest.Test(t, func(t *testing.T) {
			back := time.Now().Add(3 * time.Minute)
			s, server, send, logs := sharesByMail(t, func(int) string {
				if time.Now().Before(back) {
					return does
				}
				return mailserver.Takes
			})
			send("bao@example.com", "first")
			send("bao@example.com", "second")
			for range 30 {
				send("chi"+time.Now().Format("150405.000")+"@example.com", "another")
				time.Sleep(time.Second)
			}
			time.Sleep(15 * time.Minute)
			s.FinishMail()
			got := server.Taken()
			mine := slices.DeleteFunc(slices.Clone(got), func(subject string) bool { return subject == "another" })
			if len(got) != 32 || !slices.Equal(mine, []string{"first", "second"}) || logs.Len() != 0 {
				t.Errorf("%q: it got %d of 32, to one address %q; the log: %s", does, len(got), mine, logs)
			}
		})
	}
}

// Who is at another address doesn't wait for an email that is tried again.
func TestAnEmailTriedAgainHoldsUpNoOtherAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, server, send, _ := sharesByMail(t, func(n int) string {
			if n == 1 {
				return "451 4.7.1 later"
			}
			return mailserver.Takes
		})
		send("bao@example.com", "later")
		synctest.Wait()
		send("chi@example.com", "now")
		synctest.Wait()
		if got := server.Taken(); !slices.Equal(got, []string{"now"}) {
			t.Errorf("at once it got %q", got)
		}
		time.Sleep(15 * time.Minute)
		s.FinishMail()
		if got := server.Taken(); !slices.Equal(got, []string{"now", "later"}) {
			t.Errorf("in the end it got %q", got)
		}
	})
}

// A refusal is final, and an email the server may have taken isn't sent twice.
func TestARefusedOrTakenEmailIsSentOnce(t *testing.T) {
	for does, taken := range map[string]int{"550 5.1.1 nobody": 0, mailserver.Loses: 1, mailserver.Takes: 1} {
		synctest.Test(t, func(t *testing.T) {
			s, server, send, _ := sharesByMail(t, func(int) string { return does })
			send("bao@example.com", "made-up")
			time.Sleep(time.Hour)
			s.FinishMail()
			if server.Tries() != 1 || len(server.Taken()) != taken {
				t.Errorf("%q: %d tries, %d taken, want 1 and %d", does, server.Tries(), len(server.Taken()), taken)
			}
		})
	}
}

// Trying ends after some minutes, also for those that waited behind another.
func TestTryingAgainEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, server, send, logs := sharesByMail(t, func(int) string { return mailserver.Away })
		for range 20 {
			send("bao@example.com", "made-up")
		}
		time.Sleep(11 * time.Minute)
		tries := server.Tries()
		time.Sleep(time.Hour)
		synctest.Wait()
		if server.Tries() != tries || tries <= 20 || tries > 40 {
			t.Errorf("%d tries after 11 minutes, %d after another hour", tries, server.Tries())
		}
		if n := strings.Count(logs.String(), "sending an email about something shared failed"); n != 20 {
			t.Errorf("the log says %d failed, want 20", n)
		}
		s.FinishMail()
	})
}

// A server that stops waits for no mail server to come back, and the log says
// how many emails were not sent.
func TestAStopEndsTheWaitingAndSaysWhatWasNotSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, server, send, logs := sharesByMail(t, func(int) string { return mailserver.Away })
		for range 5 {
			send("bao@example.com", "made-up")
		}
		send("chi@example.com", "made-up")
		synctest.Wait()
		before := time.Now()
		s.FinishMail()
		if took := time.Since(before); took != 0 || server.Tries() != 2 {
			t.Errorf("stopping took %v, %d tries, want 2", took, server.Tries())
		}
		if !strings.Contains(logs.String(), "emails=6") || strings.Contains(logs.String(), "@example.com") {
			t.Errorf("the log: %s", logs)
		}
	})
}
