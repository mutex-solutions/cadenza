package sharing

import (
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// PrefixInvite starts the secret in an invite link.
const PrefixInvite = "cz_in_"

// InviteTTL is how long an invite stays open (R40).
const InviteTTL = spec.InviteDays * 24 * time.Hour

// Invite brings a copy to someone without an account: signing up from its
// link collects it (R40). Only its hash is stored.
type Invite struct {
	ID        string
	Sender    kernel.OwnerID
	Email     string
	CopyID    string
	TokenHash string
	CreatedAt time.Time
	ExpiresAt time.Time
	ClaimedAt *time.Time
}

// NewInvite makes an invite to email for copyID and returns its secret.
func NewInvite(sender kernel.OwnerID, email, copyID string, now time.Time) (*Invite, string) {
	token := kernel.NewSecret(PrefixInvite)
	return &Invite{ID: kernel.NewID("in"), Sender: sender, Email: email, CopyID: copyID, TokenHash: kernel.HashSecret(token),
		CreatedAt: now, ExpiresAt: now.Add(InviteTTL)}, token
}

// Open reports whether the invite can still be collected.
func (i *Invite) Open(now time.Time) bool { return i.ClaimedAt == nil && now.Before(i.ExpiresAt) }

// InviteRules are the server's limits on invites (R73).
type InviteRules struct {
	// Domains, when set, are the only email domains invites may go to: on
	// servers that allow SSO only, the allowed domains.
	Domains []string
}

// Check refuses an invite the rules don't allow; sentToday counts the
// sender's invites in the last day.
func (r InviteRules) Check(email string, sentToday int) error {
	if sentToday >= spec.InvitesPerDay {
		return kernel.Forbidden("you sent %d invites today, the most for one day", spec.InvitesPerDay).
			WithFix("send to people who have an account here, or wait until tomorrow")
	}
	if len(r.Domains) == 0 {
		return nil
	}
	domain := email[strings.LastIndexByte(email, '@')+1:]
	if !slices.Contains(r.Domains, domain) {
		return kernel.Forbidden("invites on this server go only to %s addresses", strings.Join(r.Domains, ", ")).
			WithFix("send to someone with an address on an allowed domain")
	}
	return nil
}
