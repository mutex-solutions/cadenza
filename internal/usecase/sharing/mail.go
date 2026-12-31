package sharing

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/onesite"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The emails that say something was shared. None carries the title or
// content, and each opens with the server's own words: the sender is named by
// handle, which holds no spaces, and their name follows on a line of its own.
// Neither is there when a mail program could make a link of it.

// mailHandle is the handle a stranger sees in mail and on the page it opens.
func mailHandle(handle string) string {
	if onesite.ReadsAsAddress(handle) {
		return ""
	}
	return handle
}

// sharedMail is an email to to about c, nil for an artifact itself, with rest
// after the opening.
func (s *Service) sharedMail(from sharingdomain.Profile, c *Copy, to, rest string) *account.Mail {
	who := "Someone on " + s.server()
	if handle := mailHandle(from.Handle); handle != "" {
		who = "@" + handle + " on " + s.server()
	}
	subject := who + " shared something with you"
	if c != nil && c.Audience == sharingdomain.AudiencePublic {
		subject = who + " shared a public page with you"
	}
	text := subject + " on Cadenza.\n"
	if name := from.MailName(); name != "" {
		text += "Name on their profile: " + name + "\n"
	}
	return &account.Mail{To: to, Subject: subject, Text: text + "\n" + rest}
}

// accountFirst is said where signing in makes nobody an account.
const accountFirst = "New here? You need an account on this server first. Ask its admin to invite you.\n\n"

// inviteMail is the email to an address without an account. A public page
// opens at once; the invite only keeps it in their Cadenza.
func (s *Service) inviteMail(ctx context.Context, from sharingdomain.Profile, c *Copy, to target, token string, expires time.Time) *account.Mail {
	sign, first := "Sign up", ""
	if !to.canJoin {
		sign, first = "Sign in", accountFirst
	}
	rest := sign + " with this email to see it: "
	if c.Audience == sharingdomain.AudiencePublic {
		rest = "Open it: " + s.link(ctx, c) + "\n\n" + sign + " with this email to keep it in your Cadenza: "
	}
	return s.sharedMail(from, c, to.email, rest+fmt.Sprintf("%s/invites/%s\n\n"+first+
		"The invitation expires on %s.\n\nStop all invites to this address: %s/invites/stop?token=%s\n",
		s.d.BaseURL, token, expires.UTC().Format("2 January 2006 UTC"), s.d.BaseURL, token))
}

// notice is the email to somebody with an account who was just sent c, nil
// when they have no confirmed address, stopped emails to it or are suspended.
// Its stop link is the one invites have.
func (s *Service) notice(ctx context.Context, r Repo, from sharingdomain.Profile, c *Copy, to target) (*account.Mail, error) {
	if to.email == "" || to.stopped || s.suspended(to.person.Owner) {
		return nil, nil
	}
	stop, token := sharingdomain.NewStopLink(c.Owner, to.email, c.ID, s.d.Clock.Now())
	if err := r.CreateShareInvite(ctx, stop); err != nil {
		return nil, err
	}
	return s.sharedMail(from, c, to.email, "Open it: "+s.link(ctx, c)+"\n\nIt is also in your Cadenza, under Shared with you.\n\n"+
		"You choose who can send to you in Settings → People.\n\nDon't want these emails? Stop them and all invitations to this email: "+
		s.d.BaseURL+"/invites/stop?token="+token+"\n"), nil
}

// noMail reports whether this server sends no email.
func (s *Service) noMail() bool { return s.d.Mailer == nil || !s.d.Mailer.Enabled() }

// mailTo sends the email about a delivery after its transaction committed. It
// goes out behind the answer, which takes as long for everybody, and after the
// emails to the same address before it: the newest invitation arrives last.
func (s *Service) mailTo(ctx context.Context, d delivered) {
	if d.mail != nil {
		wait, done := s.mailing.turn(d.mail.To)
		s.mails.Go(func() {
			defer done()
			wait()
			// The reply is already on its way. As with a send error, log the
			// failure without including anything the mailer may have seen.
			defer func() {
				if recover() != nil {
					s.log.ErrorContext(ctx, "sending an email about something shared panicked")
				}
			}()
			s.sendMail(context.WithoutCancel(ctx), d.mail)
		})
	}
}

// mailOrder is the last email on its way to each address.
type mailOrder struct {
	mu   sync.Mutex
	last map[string]chan struct{}
}

// turn takes the next place for an email to an address: wait returns once the
// one before it is done, and done lets the next one go.
func (o *mailOrder) turn(to string) (wait, done func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.last == nil {
		o.last = map[string]chan struct{}{}
	}
	before, mine := o.last[to], make(chan struct{})
	o.last[to] = mine
	wait = func() {
		if before != nil {
			<-before
		}
	}
	return wait, func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.last[to] == mine {
			delete(o.last, to)
		}
		close(mine)
	}
}

// FinishMail waits for the emails that are still going out.
func (s *Service) FinishMail() { s.mails.Wait() }

// sendMail sends one email. A failure is logged: what was sent stands.
func (s *Service) sendMail(ctx context.Context, m *account.Mail) {
	if m == nil || s.d.Mailer == nil {
		return
	}
	if err := s.d.Mailer.Send(ctx, *m); err != nil {
		s.log.WarnContext(ctx, "sending an email about something shared failed", "error", err)
	}
}
