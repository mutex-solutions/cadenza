package access

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Passkeys runs WebAuthn ceremonies. The adapter checks the
// browser's signed answers: the challenge, the origin, the relying party and
// the signature against the stored public key. State is opaque to access: it
// is kept server-side between the two halves of a ceremony and given back.
type Passkeys interface {
	// BeginRegistration returns the options for navigator.credentials.create
	// and the state to keep until FinishRegistration.
	BeginRegistration(u PasskeyUser) (options json.RawMessage, state []byte, err error)
	// FinishRegistration verifies the browser's answer and returns the new passkey.
	FinishRegistration(u PasskeyUser, state, response []byte) (*Passkey, error)
	// BeginLogin returns the options for navigator.credentials.get for any
	// passkey of this server (discoverable credentials), and the state.
	BeginLogin() (options json.RawMessage, state []byte, err error)
	// FinishLogin verifies the answer. find returns the account that owns the
	// passkey the browser used; the result is that passkey with its new counter.
	FinishLogin(state, response []byte, find func(userHandle, credentialID []byte) (PasskeyUser, error)) (*Passkey, error)
}

// PasskeyUser is an account as WebAuthn sees it.
type PasskeyUser struct {
	Account kernel.OwnerID
	// Handle is the account's opaque WebAuthn user handle: its id's bytes.
	Handle      []byte
	Name        string
	Credentials []Passkey
}

// Passkey is one registered WebAuthn credential.
type Passkey struct {
	RequireVerification bool   // set at registration, never changed by a sign-in
	ID                  []byte // the credential id
	Account             kernel.OwnerID
	Name                string
	PublicKey           []byte // COSE-encoded
	SignCount           uint32
	AAGUID              []byte
	Transports          []string
	// Backup flags as the authenticator reported them at registration.
	BackupEligible bool
	BackupState    bool
	CreatedAt      time.Time
	LastUsedAt     time.Time
}

// Mailer sends sign-in email (the email link).
type Mailer interface {
	// Configured reports whether email can be sent at all; without it the
	// email link is not offered.
	Configured() bool
	Send(ctx context.Context, m Mail) error
}

// Mail is one plain-text message.
type Mail struct {
	To      string
	Subject string
	Text    string
}

// SSO talks to a company's OpenID Connect provider. The server does
// the whole code flow; apps never talk to the provider.
type SSO interface {
	// AuthURL is where the browser goes to sign in: the provider's
	// authorization endpoint with PKCE (S256), state and nonce.
	AuthURL(ctx context.Context, c SSOConfig, r SSORequest) (string, error)
	// Exchange redeems the code with the PKCE verifier and returns the ID
	// token's claims once its signature (from the provider's published keys),
	// issuer, audience and expiry are checked. The nonce is checked by access.
	Exchange(ctx context.Context, c SSOConfig, code, verifier, redirectURI string) (*SSOClaims, error)
}

// SSOConfig is the provider an admin set up.
type SSOConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
}

// SSORequest is one sign-in attempt's protections.
type SSORequest struct {
	State         string
	Nonce         string
	CodeChallenge string // base64url(SHA-256(verifier))
	RedirectURI   string
}

// SSOClaims is what a checked ID token says about the person.
type SSOClaims struct {
	// Username is what the company calls the person (preferred_username).
	Username      string
	Issuer        string
	Subject       string
	Nonce         string
	Email         string
	EmailVerified bool
	Name          string
	Groups        []string
	// HostedDomain is the company a Google account belongs to (hd); empty for
	// a private one. It means nothing from another provider.
	HostedDomain string
	Expiry       time.Time
}

// Accounts is the account model as sign-in needs it.
type Accounts interface {
	// AccountByEmail finds the account with this verified email; NotFound if
	// none. A pending address never matches.
	AccountByEmail(ctx context.Context, email string) (*Account, error)
	// Account returns one account; NotFound if none.
	Account(ctx context.Context, id kernel.OwnerID) (*Account, error)
	// CreateSigninAccount adds an account (a first SSO sign-in that may join).
	CreateSigninAccount(ctx context.Context, a *Account) error
	// SetSigninRole changes an account's role; fromSSO marks an admin role
	// the provider's admin group gave.
	SetSigninRole(ctx context.Context, id kernel.OwnerID, role AccountRole, fromSSO bool) error
}

// Invites is the account context's invitations, and open sign-up, as
// signing up needs them. Sign-in checks the invite and emails its address;
// finishing proves the address and makes the account. SignUp makes a member
// account for an address an emailed code proved; when one already exists,
// as when two sign-ups race, it returns that one.
type Invites interface {
	HoldMode() (release func(), err error)
	NewInviteLink(ctx context.Context, actor kernel.OwnerID, web string, in account.InviteLinkInput) (account.InviteLinkOutput, error)
	CheckInviteLink(ctx context.Context, token string) error
	CheckJoin(ctx context.Context, token, name string) error
	JoinByLink(ctx context.Context, r account.JoinRepo, token, name string) (kernel.OwnerID, error)
	LinkJoined()
	InviteEmail(ctx context.Context, token string) (string, error)
	AcceptInvite(ctx context.Context, token, email, name string) (*account.Account, error)
	UseInviteTo(ctx context.Context, r account.InviteRepo, email string, id kernel.OwnerID) (role string, err error)
	SignUp(ctx context.Context, email string) (*account.Account, error)
}

// AccountRole is an account's role on a Public or Hosted server.
type AccountRole string

// The roles (words.md).
const (
	AccountOwner  AccountRole = "owner"
	AccountAdmin  AccountRole = "admin"
	AccountMember AccountRole = "member"
)

// Account is a person who can sign in.
type Account struct {
	ID kernel.OwnerID
	// Email is the verified address; empty until one is verified. Only it
	// routes sign-in links and conflicts.
	Email string
	// PendingEmail is an address waiting for verification; it is never an
	// identity until verified.
	PendingEmail string
	Name         string
	Role         AccountRole
	Suspended    bool // an admin suspended the account
	RoleFromSSO  bool // the admin role came from the provider's admin group
	CreatedAt    time.Time
}
