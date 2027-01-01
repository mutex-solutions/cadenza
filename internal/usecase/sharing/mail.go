package sharing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
func (s *Service) sharedMail(from sharingdomain.Profile, c *Copy, to, rest string) account.Mail {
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
	return account.Mail{To: to, Subject: subject, Text: text + "\n" + rest}
}

// accountFirst is said where signing in makes nobody an account.
const accountFirst = "New here? You need an account on this server first. Ask its admin to invite you.\n\n"

// inviteMail is the email to an address without an account. A public page
// opens at once; the invite only keeps it in their Cadenza.
func (s *Service) inviteMail(ctx context.Context, from sharingdomain.Profile, c *Copy, to target, token string, expires time.Time) *sharedEmail {
	sign, first := "Sign up", ""
	if !to.canJoin {
		sign, first = "Sign in", accountFirst
	}
	rest := sign + " with this email to see it: "
	if c.Audience == sharingdomain.AudiencePublic {
		rest = "Open it: " + s.link(ctx, c) + "\n\n" + sign + " with this email to keep it in your Cadenza: "
	}
	m := s.sharedMail(from, c, to.email, rest+fmt.Sprintf("%s/invites/%s\n\n"+first+
		"The invitation expires on %s.\n\nStop all invites to this address: %s/invites/stop?token=%s\n",
		s.d.BaseURL, token, expires.UTC().Format("2 January 2006 UTC"), s.d.BaseURL, token))
	return &sharedEmail{Mail: m, about: &mailAbout{sender: c.Owner, invite: kernel.HashSecret(token), copyID: c.ID, path: c.path()}}
}

// notice is the email to somebody with an account who was just sent c, nil
// when they have no confirmed address, stopped emails to it or are suspended.
// Its stop link is the one invites have. state is where c stands for them.
func (s *Service) notice(ctx context.Context, r Repo, from sharingdomain.Profile, c *Copy, to target, state string) (*sharedEmail, error) {
	if to.email == "" || to.stopped || s.suspended(to.person.Owner) {
		return nil, nil
	}
	stop, token := sharingdomain.NewStopLink(c.Owner, to.email, c.ID, s.d.Clock.Now())
	if err := r.CreateShareInvite(ctx, stop); err != nil {
		return nil, err
	}
	m := s.sharedMail(from, c, to.email, "Open it: "+s.link(ctx, c)+"\n\nIt is also in your Cadenza, under Shared with you.\n\n"+
		"You choose who can send to you in Settings → People.\n\nDon't want these emails? Stop them and all invitations to this email: "+
		s.d.BaseURL+"/invites/stop?token="+token+"\n")
	return &sharedEmail{Mail: m, about: &mailAbout{sender: c.Owner, person: to.person.Owner, copyID: c.ID, path: c.path(), state: state}}, nil
}

// noMail reports whether this server sends no email.
func (s *Service) noMail() bool { return s.d.Mailer == nil || !s.d.Mailer.Enabled() }

// mailTo sends the email about a delivery after its transaction committed. It
// goes out behind the answer, which takes as long for everybody, and after the
// emails to the same address before it: the newest invitation arrives last. A
// mail server that is away for a moment gets it some minutes later, if it still
// holds then (mail_still.go).
func (s *Service) mailTo(ctx context.Context, d delivered) {
	if d.mail != nil {
		turn := s.mailing.Join(d.mail.To)
		s.mails.Go(func() {
			// The reply is already on its way. As with a send error, log the
			// failure without including anything the mailer may have seen.
			defer func() {
				if recover() != nil {
					s.log.ErrorContext(ctx, "sending an email about something shared panicked")
				}
			}()
			s.sendMail(context.WithoutCancel(ctx), turn, d.mail)
		})
	}
}

// FinishMail waits for the emails that are still going out. From then on none
// is tried again; the log says how many were given up for that.
func (s *Service) FinishMail() {
	s.endTries()
	s.mails.Wait()
	if n := s.unsent.Swap(0); n > 0 {
		s.log.Warn("the server stopped before emails about something shared were sent", "emails", n)
	}
}

// sendMail sends one email. A failure is logged: what was shared stands.
func (s *Service) sendMail(ctx context.Context, turn *account.MailTurn, m *sharedEmail) {
	err := turn.Send(s.trying, func() error { //nolint:contextcheck // trying ends when the server stops, not with the request
		if s.d.Mailer == nil {
			return nil
		}
		return s.d.Mailer.Send(ctx, m.Mail)
	}, func() (bool, error) { return s.mailOver(ctx, m) })
	switch {
	case errors.Is(err, account.ErrMailStopped):
		s.unsent.Add(1)
	case err != nil:
		s.log.WarnContext(ctx, "sending an email about something shared failed", "error", err)
	}
}
