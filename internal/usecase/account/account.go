// Package account is who has a workspace on this server and how the server
// runs (ADR-0011): the mode (Local or Public), accounts and their roles,
// invites, quotas, reports and the admins' log, and moving an account between
// servers by export and import (R75).
//
// An account's id is the owner id on everything it owns, so every other
// context already keeps accounts apart. Signing in is another context's work
// (ADR-0015); this one gives it the hooks it calls: Create, AcceptInvite,
// ByEmail and CheckSignIn.
package account

import (
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Lifetimes and limits.
const (
	InviteTTL            = 14 * 24 * time.Hour // R40
	DefaultInvitesPerDay = 20                  // per inviter (T17)
	MaxSnapshot          = 256 << 10           // bytes of a report's snapshot
	maxName              = 80
	maxEmail             = 254
	maxReason            = 1000
)

// Account is one workspace and the person who signs in to it.
type Account struct {
	ID          kernel.OwnerID
	Email       string
	Name        string
	Role        string // spec.RoleOwner, RoleAdmin or RoleMember
	CreatedAt   time.Time
	SuspendedAt *time.Time
}

// Suspended reports whether an admin suspended the account.
func (a *Account) Suspended() bool { return a.SuspendedAt != nil }

// Admin reports whether the account may run the server: the owner or an admin.
func (a *Account) Admin() bool { return a.Role == spec.RoleOwner || a.Role == spec.RoleAdmin }

// Label is how admins see the account: its name, else its email, else its id.
func (a *Account) Label() string {
	switch {
	case a.Name != "":
		return a.Name
	case a.Email != "":
		return a.Email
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
}

// Usable reports whether the invite can still be accepted at now.
func (i *Invite) Usable(now time.Time) bool { return i.ClosedAt == nil && now.Before(i.ExpiresAt) }

// Report is something a person or a visitor reported to the admins.
type Report struct {
	ID        string
	Kind      string // spec.ReportCopy or spec.ReportAccount
	AccountID kernel.OwnerID
	TargetRef string // the copy's id, or the reported account's
	Title     string
	Reason    string
	Reporter  string
	Snapshot  string // empty in lists
	Status    string
	HandledBy kernel.OwnerID
	Note      string
	CreatedAt time.Time
	ClosedAt  *time.Time
}

// Action is one entry of the admins' log.
type Action struct {
	ID     string
	At     time.Time
	Actor  kernel.OwnerID
	Action string
	Target string
	Detail string
}

// NormalizeEmail lowercases and trims an address; it returns "" for one that
// is not plausibly an address.
func NormalizeEmail(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	at := strings.LastIndexByte(s, '@')
	if len(s) > maxEmail || at < 1 || at == len(s)-1 || strings.ContainsAny(s, " \t\r\n<>,;\"") ||
		!strings.Contains(s[at+1:], ".") {
		return ""
	}
	return s
}

// validRole reports whether r is a role an admin can give.
func validRole(r string) bool { return r == spec.RoleAdmin || r == spec.RoleMember }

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
