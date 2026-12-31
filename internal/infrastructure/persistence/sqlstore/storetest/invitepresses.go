// Two presses at the same moment on an invitation, each of which looked before the other was done.

package storetest

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// lookedFirst runs then once, after its caller looked for an earlier attempt.
type lookedFirst struct {
	access.Store
	once sync.Once
	then func()
}

func (s *lookedFirst) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return s.Store.InTx(ctx, func(r access.Repo) error { return fn(lookedFirstRepo{r, s}) })
}

type lookedFirstRepo struct {
	access.Repo
	s *lookedFirst
}

func (r lookedFirstRepo) EmailCodeAsked(ctx context.Context, c *access.EmailCode, since time.Time) (bool, error) {
	asked, err := r.Repo.EmailCodeAsked(ctx, c, since)
	r.s.once.Do(r.s.then)
	return asked, err
}

type invitedAddress struct{ access.Invites }

func (invitedAddress) InviteEmail(context.Context, string) (string, error) {
	return "asked-at-once@example.com", nil
}

type allMail struct {
	mu   sync.Mutex
	sent []access.Mail
}

func (m *allMail) Configured() bool { return true }
func (m *allMail) Send(_ context.Context, mail access.Mail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, mail)
	return nil
}

// InviteEmailAskedAtOnce has one browser ask twice for an invitation's email:
// the second press has looked and found nothing when the first one comes.
// between runs the first press then: to its end where two can write at once.
func InviteEmailAskedAtOnce(t *testing.T, s Store, between func(press func())) {
	mail := &allMail{}
	signin := func(st access.Store) *access.Signin {
		return access.NewSignin(access.SigninDeps{Store: st, Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0), Mailer: mail,
			BaseURL: "https://cadenza.test", Invites: invitedAddress{}})
	}
	c := access.Client{IP: "203.0.113.7", Binding: "browser"}
	first := make(chan error, 1)
	second := signin(&lookedFirst{Store: s.Access(), then: func() {
		between(func() { first <- signin(s.Access()).InviteEmailLink(ctx, c, "cz_inv_one") })
	}})
	must(t, second.InviteEmailLink(ctx, c, "cz_inv_one"))
	must(t, <-first)
	if len(mail.sent) != 1 {
		t.Errorf("%d emails, want 1", len(mail.sent))
	}
	_, link, _ := strings.Cut(mail.sent[0].Text, "#token=")
	link, _, _ = strings.Cut(link, "&")
	if _, err := s.Access().TakeEmailLink(ctx, kernel.HashSecret(link), access.CodeInvite, kernel.HashSecret(c.Binding), t0, access.EmailCodeTries); err != nil {
		t.Errorf("the first link is dead: %v", err)
	}
}
