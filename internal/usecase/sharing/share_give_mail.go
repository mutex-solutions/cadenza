package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// givenAs is where a person stands with an artifact right after it was given.
type givenAs struct {
	// token is that of the link in the email, whose id is linkID; "" for a
	// handle.
	token, linkID string
	// state and offered are those of the person's row, "" without one.
	state, offered string
}

// standsAs is givenAs of p, whose mailed link is l.
func standsAs(p *SharePerson, l *MailedLink, now time.Time) givenAs {
	return givenAs{state: p.State, offered: offered(p, l, now)}
}

// givenMail is the email about an artifact, nil when none goes out. With a
// token it opens only for the account with the address it is sent to. It has no
// title, as every email about something shared.
func (s *Service) givenMail(ctx context.Context, r Repo, from sharingdomain.Profile, g giving, as givenAs) (*sharedEmail, error) {
	if g.to.email == "" || g.to.stopped {
		return nil, nil
	}
	about := &mailAbout{sender: g.owner, artifactID: g.artifactID, linkID: as.linkID, role: g.role, state: as.state, offered: as.offered}
	may := "You can view it after you accept."
	if g.role == librarydomain.RoleEdit {
		may = "You can view and edit it after you accept."
	}
	if token := as.token; token != "" {
		about.invite = kernel.HashSecret(token)
		sign, first := "Sign in or sign up", ""
		if !g.to.canJoin {
			sign, first = "Sign in", accountFirst
		}
		m := s.sharedMail(from, nil, g.to.email, may+"\n\n"+sign+" with this email to see it: "+s.d.BaseURL+"/invites/"+token+"\n\n"+first+
			"The invitation expires on "+g.ends.UTC().Format("2 January 2006 UTC")+".\n\nStop all invites to this address: "+
			s.d.BaseURL+"/invites/stop?token="+token+"\n")
		return &sharedEmail{Mail: m, about: about}, nil
	}
	about.person = g.to.person.Owner
	stop, token := sharingdomain.NewStopLink(g.owner, g.to.email, g.artifactID, g.now)
	if err := r.CreateShareInvite(ctx, stop); err != nil {
		return nil, err
	}
	m := s.sharedMail(from, nil, g.to.email, may+"\n\nOpen Shared with you: "+s.d.WebURL()+"/shared\n\nYou choose who can send to you in Settings → People.\n\n"+
		"Don't want these emails? Stop them and all invitations to this email: "+s.d.BaseURL+"/invites/stop?token="+token+"\n")
	return &sharedEmail{Mail: m, about: about}, nil
}
