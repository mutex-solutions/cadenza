package accessdomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Key prefixes.
const (
	PrefixWebSession = "cz_ws_"
	PrefixAppAccess  = "cz_at_"
	PrefixRefresh    = "cz_rt_"
	PrefixMachine    = "cz_mk_"
	PrefixSession    = "cz_sk_"
)

// Lifetimes.
const (
	WebSessionTTL     = 30 * 24 * time.Hour
	SessionKeyIdleTTL = 7 * 24 * time.Hour
	PairingTTL        = 10 * time.Minute
	TouchEvery        = time.Minute // how often last-used times are written
	// MachineIdleTTL ends a machine's key after this long unused: the
	// machine pairs again with `cadenza login`.
	MachineIdleTTL = 90 * 24 * time.Hour
)

// SingletonOwnerID is the id of the owner first-run setup creates. It is the
// primary key, so two concurrent setups insert the same row and only one wins.
const SingletonOwnerID kernel.OwnerID = "o_owner"

// Owner is the one person who owns this server.
type Owner struct {
	ID           kernel.OwnerID
	PasswordHash string
	CreatedAt    time.Time
	// EmailSetup is an owner made by email setup, without a password. A
	// password set for it later follows the sign-in settings and needs a
	// passkey too; it never gets the v0.1 password-only path.
	EmailSetup bool
}

// WebSession is a logged-in browser or app.
type WebSession struct {
	TokenHash string
	Owner     kernel.OwnerID
	DeviceID  string // the approved device it belongs to (Local mode); "" for a password login
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Machine is a paired computer or VM.
type Machine struct {
	ID         string
	Owner      kernel.OwnerID
	Name       string
	KeyHash    string
	CreatedAt  time.Time
	LastSeenAt time.Time
	RemovedAt  *time.Time
	// ApprovedBy is the phone or browser that approved its pairing
	// (Principal.Client); "" when the server's own computer did, or for one
	// paired before this was kept.
	ApprovedBy string
}

// Removed reports whether the machine was removed by the owner.
func (m *Machine) Removed() bool { return m.RemovedAt != nil }

// Idle reports whether the machine's key went unused for MachineIdleTTL by
// now, counting from its pairing if it was never seen.
func (m *Machine) Idle(now time.Time) bool {
	last := m.LastSeenAt
	if last.Before(m.CreatedAt) {
		last = m.CreatedAt
	}
	return now.Sub(last) >= MachineIdleTTL
}

// Pairing statuses. Claimed means the machine has collected its key.
const (
	PairingPending  = "pending"
	PairingApproved = "approved"
	PairingClaimed  = "claimed"
)

// Pairing is one attempt to pair a CLI with a short code.
type Pairing struct {
	ID         string
	Code       string
	SecretHash string
	Hostname   string
	Status     string
	// PrivateOrigin records that the pairing started from a private or loopback
	// address, so the one-click waiting list can show only LAN-origin attempts.
	PrivateOrigin bool
	// Source is a hash of the network source of a listed pairing (its IPv4
	// address or IPv6 /64); empty when it is not listed.
	Source      string
	Owner       kernel.OwnerID // set on approval
	MachineID   string         // set on approval
	MachineName string
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// Expired reports whether a pairing can no longer be approved or claimed.
func (p *Pairing) Expired(now time.Time) bool { return !now.Before(p.ExpiresAt) }

// AgentSession is one run of an agent on a machine, identified by the agent's
// own session id so that resuming the agent keeps the same session.
type AgentSession struct {
	ID         string
	Owner      kernel.OwnerID
	MachineID  string
	Agent      string
	ExternalID string
	Cwd        string
	Repo       string
	KeyHash    string
	CreatedAt  time.Time
	LastUsedAt time.Time
	RevokedAt  *time.Time
}

// Usable reports whether the session's key still works at now.
func (s *AgentSession) Usable(now time.Time) bool {
	return s.RevokedAt == nil && now.Sub(s.LastUsedAt) < SessionKeyIdleTTL
}

// Role is what kind of caller a Principal is. A person's role is their
// account's role, read on every request, so a demoted admin loses admin calls
// at once.
type Role string

// The roles a principal can have. Owner, admin and member are people signed
// in on a browser or phone; machine and session are agents' keys.
const (
	RoleOwner   Role = "owner"  // the server's owner account; there is one
	RoleAdmin   Role = "admin"  // an account that runs the server with the owner
	RoleMember  Role = "member" // an account with its own workspace and nothing more
	RoleMachine Role = "machine"
	RoleSession Role = "session"
	// RoleHostKey is another server publishing copies with a host key
	// (sharing); it reaches only the copies that key made.
	RoleHostKey Role = "host-key"
)

// PersonRole is the principal role of an account role; anything unknown is a
// member, the least a person can do.
func PersonRole(accountRole string) Role {
	switch r := Role(accountRole); r {
	case RoleOwner, RoleAdmin:
		return r
	}
	return RoleMember
}

// PersonDetails is the display information read alongside a person's role.
// It describes that request only, never the state for a later change.
type PersonDetails struct {
	Name, Email, PendingEmail string
}

// Principal is an authenticated caller.
type Principal struct {
	Details     *PersonDetails `json:"-"`
	Role        Role
	Owner       kernel.OwnerID
	MachineID   string // machine and session
	MachineName string // machine and session
	SessionID   string // session
	ExternalID  string `json:"-"` // the session name the agent supplied
	Agent       string // session
	DeviceID    string // owner: the signed-in device
	Method      string // owner: how that device signed in
	HostKeyID   string // host key
	// WebSession is the hash of a Local-mode device's web session (owner),
	// and WebDevice the approved device it belongs to.
	WebSession string
	WebDevice  string
	// ClientName is the name of the owner's device: the signed-in one, or
	// the one approved in Local mode.
	ClientName string
	// OwnSignIn is set when a person signed in on this device itself: it was
	// neither approved by code nor handed from another sign-in.
	OwnSignIn bool `json:"-"`
	// CookieUntil is set when this request renewed a browser's session: the
	// session cookie is set again to last until then. Zero otherwise.
	CookieUntil time.Time
}

// SignIn names the owner's sign-in a request came with, for things that
// should end with it: a device ID, or ParentWebSession and a session hash.
// "" for the console and non-owner keys.
func (p *Principal) SignIn() string {
	switch {
	case p.DeviceID != "":
		return p.DeviceID
	case p.WebSession != "":
		return ParentWebSession + p.WebSession
	}
	return ""
}

// Client is the phone or browser the owner's request came from, as Settings
// lists it: the signed-in device, or the device approved in Local mode. Both
// are "" for the console and non-owner keys.
func (p *Principal) Client() (id, name string) {
	if id = p.DeviceID; id == "" {
		id = p.WebDevice
	}
	if id == "" {
		return "", ""
	}
	return id, p.ClientName
}

// Person reports whether the caller is a signed-in person, whatever their role.
func (p *Principal) Person() bool {
	return p.Role == RoleOwner || p.Role == RoleAdmin || p.Role == RoleMember
}

// Admin reports whether the caller is a person who runs the server: the owner or an admin.
func (p *Principal) Admin() bool { return p.Role == RoleOwner || p.Role == RoleAdmin }

// KnownAgents maps known agent names to their display names. Anything else
// is stored as given, lowercased.
var KnownAgents = map[string]string{
	"claude-code": "Claude Code",
	"codex":       "Codex",
	"gemini":      "Gemini",
	"hermes":      "Hermes",
	"cursor":      "Cursor",
	"opencode":    "OpenCode",
	"dsh":         "DeepSeek Harness",
}

// AgentLabel is the display name of an agent, e.g. "Claude Code".
func AgentLabel(agent string) string {
	if l, ok := KnownAgents[agent]; ok {
		return l
	}
	if agent == "" {
		return "Agent"
	}
	return agent
}

// KnownAgent is the display name of an agent Cadenza knows, by its name or by
// that display name; false for any other, which named itself.
func KnownAgent(agent string) (string, bool) {
	label := AgentLabel(agent)
	for _, known := range KnownAgents {
		if label == known {
			return known, true
		}
	}
	return "", false
}
