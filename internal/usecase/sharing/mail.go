package sharing

import (
	"context"
	"fmt"
	"regexp"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The emails that say something was shared. None carries the title or
// content, and each opens with the server's own words: the sender is named by
// handle, which holds no spaces, and their name follows on a line of its own.

// sharedMail is an email to to about c, nil for an artifact itself, with rest
// after the opening.
func (s *Service) sharedMail(from sharingdomain.Profile, c *Copy, to, rest string) *account.Mail {
	who := "Someone on " + s.server()
	if from.Handle != "" {
		who = "@" + from.Handle + " on " + s.server()
	}
	subject := who + " shared something with you"
	if c != nil && c.Audience == sharingdomain.AudiencePublic {
		subject = who + " shared a public page with you"
	}
	text := subject + " on Cadenza.\n"
	if name := mailName(from); name != "" {
		text += "Name on their profile: " + name + "\n"
	}
	return &account.Mail{To: to, Subject: subject, Text: text + "\n" + rest}
}

// accountFirst is said where signing in makes nobody an account.
const accountFirst = "New here? You need an account on this server first. Ask its admin to invite you.\n\n"

// inviteMail is the email to an address without an account. A public page
// opens at once; the invite only keeps it in their Cadenza.
func (s *Service) inviteMail(ctx context.Context, from sharingdomain.Profile, c *Copy, to target, token string) *account.Mail {
	sign, first := "Sign up", ""
	if !to.canJoin {
		sign, first = "Sign in", accountFirst
	}
	rest := sign + " with this email to see it: "
	if c.Audience == sharingdomain.AudiencePublic {
		rest = "Open it: " + s.link(ctx, c) + "\n\n" + sign + " with this email to keep it in your Cadenza: "
	}
	return s.sharedMail(from, c, to.email, rest+fmt.Sprintf("%s/invites/%s\n\n"+first+
		"The invitation expires in %d days.\n\nStop all invites to this address: %s/invites/stop?token=%s\n",
		s.d.BaseURL, token, sharingdomain.InviteDays, s.d.BaseURL, token))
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

// linkLike is text a mail program may turn into a link: an address with a
// scheme or "www.", a domain, or an email address. A domain can have accents
// or unseen characters around its dot, and the full stops of Chinese and
// Japanese count as one.
var linkLike = regexp.MustCompile(`(?i)://|www\.|@|[\pL\pN][\pM\p{Cf}]*[.\x{3002}\x{FF0E}\x{FF61}]\p{Cf}*[\pL\pN]`)

// mailName is the sender's name as an email to a stranger may show it: none
// when it could become a link there.
func mailName(from sharingdomain.Profile) string {
	name := kernel.CleanName(from.Name)
	if linkLike.MatchString(name) {
		return ""
	}
	return name
}

// noMail reports whether this server sends no email.
func (s *Service) noMail() bool { return s.d.Mailer == nil || !s.d.Mailer.Enabled() }

// mailTo sends the email about a delivery after its transaction committed. It
// goes out behind the answer, which takes as long for everybody.
func (s *Service) mailTo(ctx context.Context, d delivered) {
	if d.mail != nil {
		s.mails.Go(func() {
			// The reply is already on its way. As with a send error, log the
			// failure without including anything the mailer may have seen.
			defer func() {
				if recover() != nil {
					s.log.Error("sending an email about something shared panicked")
				}
			}()
			s.sendMail(context.WithoutCancel(ctx), d.mail)
		})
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
