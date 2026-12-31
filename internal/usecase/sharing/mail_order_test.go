package sharing

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// slowMailer takes each email at once and hands it over when let is closed.
type slowMailer struct {
	Mailer
	took chan string
	let  chan struct{}
}

func (m slowMailer) Send(_ context.Context, mail account.Mail) error {
	m.took <- mail.Text
	<-m.let
	return nil
}

// Emails to one address go out in the order things were shared, however slow
// the mail server is: the newest invitation is the last to arrive. Another
// address waits for none of them.
func TestEmailsToOneAddressKeepTheirOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := slowMailer{took: make(chan string, 4), let: make(chan struct{})}
		s := NewService(Deps{Mailer: m})
		took := func() (texts []string) {
			for len(m.took) > 0 {
				texts = append(texts, <-m.took)
			}
			return texts
		}
		send := func(to, text string) {
			s.mailTo(t.Context(), delivered{mail: &account.Mail{To: to, Text: text}})
			synctest.Wait()
		}
		send("bao@example.com", "first")
		send("bao@example.com", "second")
		send("bao@example.com", "third")
		send("chi@example.com", "another address")
		if got := took(); !slices.Equal(got, []string{"first", "another address"}) {
			t.Errorf("while the first is on its way the mail server has %q", got)
		}
		close(m.let)
		s.FinishMail()
		if got := took(); !slices.Equal(got, []string{"second", "third"}) {
			t.Errorf("then it gets %q", got)
		}
		if len(s.mailing.last) != 0 {
			t.Errorf("%d addresses are kept after their emails went out", len(s.mailing.last))
		}
	})
}
