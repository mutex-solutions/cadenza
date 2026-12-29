package account

import (
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Lifetimes and limits.
const (
	InviteTTL            = 14 * 24 * time.Hour
	DefaultInvitesPerDay = kernel.InvitationsPerDay // per inviter
	MaxSnapshot          = 512 << 10                // bytes of a report's snapshot: the longest canvas whole
	maxName              = 80
	maxEmail             = 254
	maxReason            = 1000
)

// Account is one workspace and the person who signs in to it.
type Account struct {
	ID kernel.OwnerID
	// Email is the verified address; empty until one is verified. It is the
	// only address that identifies the account.
	Email string
	// PendingEmail is an address waiting for its emailed verification link;
	// it is not an identity and must never route shares or sign-in.
	PendingEmail string
	Name         string
	Role         string // spec.RoleOwner, RoleAdmin or RoleMember
	CreatedAt    time.Time
	SuspendedAt  *time.Time
}

// Suspended reports whether an admin suspended the account.
func (a *Account) Suspended() bool { return a.SuspendedAt != nil }

// Admin reports whether the account may run the server: the owner or an admin.
func (a *Account) Admin() bool { return a.Role == RoleOwner || a.Role == RoleAdmin }

// invites reports whether the invitations the account made work.
func (a *Account) invites() bool { return a.Admin() && !a.Suspended() }

// Label uses the name or email and never shows the unnamed owner's internal ID.
func (a *Account) Label() string {
	name := kernel.CleanName(a.Name)
	switch {
	case name != "":
		return name
	case a.Email != "":
		return a.Email
	case a.Role == RoleOwner:
		return "Owner"
	}
	return string(a.ID)
}

// Quota is an account's limits. Zero means no limit.
type Quota struct {
	MaxArtifacts int64
	MaxBytes     int64
}

// Invite is an invitation to make an account.
type Invite struct {
	ID         string
	TokenHash  string
	Email      string
	Role       string
	InvitedBy  kernel.OwnerID
	CreatedAt  time.Time
	ExpiresAt  time.Time
	AcceptedBy kernel.OwnerID
	ClosedAt   *time.Time
	// SenderOut is whether its sender is suspended or no admin now. Lists leave
	// it out.
	SenderOut bool
}

// Usable reports whether the invite can still be accepted at now.
func (i *Invite) Usable(now time.Time) bool {
	return i.ClosedAt == nil && now.Before(i.ExpiresAt) && !i.SenderOut
}

// Report is something a person or a visitor reported to the admins.
type Report struct {
	ID        string
	Kind      string // spec.ReportCopy or spec.ReportAccount
	AccountID kernel.OwnerID
	TargetRef string // the copy's id, what the sharing context names an artifact by, or the reported account's
	Title     string
	Reason    string
	Reporter  string // a name, for the admins
	Snapshot  string // empty in lists
	Status    string
	HandledBy kernel.OwnerID
	Note      string
	CreatedAt time.Time
	ClosedAt  *time.Time
	// ShownAt is since when the copy held what Snapshot shows; zero in lists
	// and on reports from before this was kept.
	ShownAt time.Time
	// SeenVersion is the older version the reporter had open, or 0.
	SeenVersion int
	// ReporterID is the reporter's account; empty for a visitor, in lists and
	// on reports from before this was kept.
	ReporterID kernel.OwnerID
}

// Action is one entry of the admins' log.
type Action struct {
	ID     string
	At     time.Time
	Actor  kernel.OwnerID
	Action string
	Target string
	Detail string

	// What the server still knows of those it names, filled in when the log is
	// read: nil for one that is no account or was deleted.
	By, About *Account
	// InviteEmail is whom a revoked invite was for, while the invite is kept.
	InviteEmail string
}

// NormalizeEmail lowercases and trims an address; it returns "" for one that
// is not plausibly an address.
func NormalizeEmail(s string) string {
	if kernel.CheckMailAddress(s) != nil {
		return ""
	}
	s = strings.ToLower(strings.TrimSpace(s))
	at := strings.LastIndexByte(s, '@')
	if len(s) > maxEmail || at < 1 || at == len(s)-1 || strings.ContainsAny(s, " \t\r\n<>,;\"") ||
		!strings.Contains(s[at+1:], ".") {
		return ""
	}
	return s
}

// validRole reports whether r is a role an admin can give (never owner).
func validRole(r string) bool { return r == RoleAdmin || r == RoleMember }

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}
