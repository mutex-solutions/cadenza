package sharingdomain

import (
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// PrefixInvite starts the secret in an invite link.
const PrefixInvite = "cz_in_"

// Invite brings a copy to someone without an account: signing up from its
// link collects it. Only its hash is stored.
type Invite struct {
	ID        string
	Sender    kernel.OwnerID
	Email     string
	CopyID    string
	TokenHash string
	CreatedAt time.Time
	ExpiresAt time.Time
	ClaimedAt *time.Time
	// EmailOnly invites are for the account with this confirmed address.
	// Those from before v0.3.9 are for whoever has the link.
	EmailOnly bool
}

// NewInvite makes an invite to email for copyID and returns its secret.
func NewInvite(sender kernel.OwnerID, email, copyID string, now time.Time) (*Invite, string) {
	token := kernel.NewSecret(PrefixInvite)
	return &Invite{ID: kernel.NewID("in"), Sender: sender, Email: email, CopyID: copyID, TokenHash: kernel.HashSecret(token),
		CreatedAt: now, ExpiresAt: now.Add(InviteTTL), EmailOnly: true}, token
}

// Open reports whether the invite can still be collected.
func (i *Invite) Open(now time.Time) bool { return i.ClaimedAt == nil && now.Before(i.ExpiresAt) }

// For reports whether the account with this confirmed address ("" for none)
// may collect the invite.
func (i *Invite) For(confirmed string) bool {
	return !i.EmailOnly || confirmed != "" && strings.EqualFold(confirmed, i.Email)
}

// InviteRules are the server's limits on invites.
type InviteRules struct {
	// Domains, when set, are the only email domains invites may go to: on
	// servers that allow SSO only, the allowed domains.
	Domains []string
}

// Check refuses an invite the rules don't allow; sentToday counts the
// sender's invites in the last day.
func (r InviteRules) Check(email string, sentToday int) error {
	if sentToday >= InvitesPerDay {
		return kernel.Forbidden("you sent %d invites today, the most for one day", InvitesPerDay).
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
