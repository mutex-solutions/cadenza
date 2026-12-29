package sharing

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// An app that sends to several people makes one call for each, and names each
// with an id of its own. When the answer to one is lost it asks again with the
// same id, and gets the copy the first call made instead of a refusal.

var sendIDForm = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// sentBefore returns the copy an earlier call of the same send made or finished, nil for
// none, and gives m the id that copy gets. The id also stands for the
// artifact, the place, the address and the version: with another of them it
// is another send, which the rule of one copy for each address judges.
func (s *Service) sentBefore(ctx context.Context, m *sending) (*sharingdomain.Sent, error) {
	if !sendIDForm.MatchString(m.in.SendID) {
		return nil, kernel.Invalid("send_id must be 8 to 64 letters, digits, dashes or underscores")
	}
	m.sentID = kernel.DerivedID("sc", strings.Join([]string{"send", string(m.owner), m.in.SendID, m.artifactID, m.in.HostID,
		strconv.Itoa(m.in.Version), sharingdomain.Address(m.in.To)}, " "))
	x, err := s.d.Store.SentBySend(ctx, m.owner, m.sentID)
	switch {
	case kernel.Is(err, kernel.KindNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	case x.Removed():
		return nil, kernel.NotFound("the copy for %s was sent and then removed", strings.TrimSpace(m.in.To)).
			WithFix("send it again to make a new one")
	case x.Unfinished():
		return nil, nil // its source never answered: asking again finishes it
	}
	return x, nil
}

// wireOf is sent as the apps show it, unless err.
func (s *Service) wireOf(ctx context.Context, sent *sharingdomain.Sent, err error) (SentCopy, error) {
	if err != nil {
		return SentCopy{}, err
	}
	out, err := s.sentWire(ctx, sent, "")
	if err == nil && sent.To != "" {
		out.NoMail = s.noMailAt(ctx, sent)
	}
	return out, err
}

// noMailAt reports whether the server that holds sent sends no email. A host
// that can't be asked now says nothing: the copy is there either way.
func (s *Service) noMailAt(ctx context.Context, sent *sharingdomain.Sent) bool {
	if sent.HostID == "" {
		return s.noMail()
	}
	h, err := s.askable(ctx, sent.Owner, sent.HostID)
	var can ShareHostCan
	if err == nil {
		can, err = s.hostCan(ctx, h)
	}
	if err != nil {
		s.log.WarnContext(ctx, "asking a source whether it sends email failed", "copy", sent.ID, "error", err)
	}
	return can.NoMail
}

// SendCounts separates copies and public pages, notices about pages and gifts of originals.
type SendCounts struct{ Copies, Told, Given int }

// sentThisHour counts what owner sent from here in the last hour: copies to
// people, public pages, whom they told about those, and artifacts they gave.
func sentThisHour(ctx context.Context, r Repo, owner kernel.OwnerID, now time.Time) (int, error) {
	n, err := r.CountSendsSince(ctx, owner, now.Add(-time.Hour))
	return n.Copies + n.Told + n.Given, err
}

func (s *Service) limits(owner kernel.OwnerID) kernel.AccountLimits {
	if s.d.Accounts == nil {
		return kernel.DefaultLimits(false)
	}
	return s.d.Accounts.Limits(owner)
}

// sendsLeft is what owner may still send to people here, by the counts deliver
// and invite check; nil when unrestricted or on a Local server. Every email
// address takes one of the invites, whether or not it has an account.
func (s *Service) sendsLeft(ctx context.Context, owner kernel.OwnerID) (*SendsLeft, error) {
	limits := s.limits(owner)
	if !s.publicMode() || limits.CopiesPerHour == 0 {
		return nil, nil
	}
	now := s.d.Clock.Now()
	copies, err := sentThisHour(ctx, s.d.Store, owner, now)
	if err != nil {
		return nil, err
	}
	invites, err := s.d.Store.CountShareInvitesSince(ctx, owner, now.Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	return &SendsLeft{Copies: max(0, limits.CopiesPerHour-copies), Invites: max(0, limits.ShareInvitesPerDay-invites)}, nil
}
