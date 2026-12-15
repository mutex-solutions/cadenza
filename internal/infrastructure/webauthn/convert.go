package webauthn

import (
	"github.com/go-webauthn/webauthn/protocol"
	gowebauthn "github.com/go-webauthn/webauthn/webauthn"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// attestationNone is the format and type of every passkey registered here:
// attestation is never requested.
const attestationNone = "none"

// user is an account as go-webauthn's User interface needs it.
type user struct {
	u     access.PasskeyUser
	creds []gowebauthn.Credential
}

func newUser(u access.PasskeyUser) *user {
	creds := make([]gowebauthn.Credential, len(u.Credentials))
	for i := range u.Credentials {
		creds[i] = toCredential(&u.Credentials[i])
	}
	return &user{u: u, creds: creds}
}

func (u *user) WebAuthnID() []byte                           { return u.u.Handle }
func (u *user) WebAuthnName() string                         { return u.u.Name }
func (u *user) WebAuthnDisplayName() string                  { return u.u.Name }
func (u *user) WebAuthnCredentials() []gowebauthn.Credential { return u.creds }

// toCredential is a stored passkey as go-webauthn verifies it.
func toCredential(p *access.Passkey) gowebauthn.Credential {
	transports := make([]protocol.AuthenticatorTransport, len(p.Transports))
	for i, t := range p.Transports {
		transports[i] = protocol.AuthenticatorTransport(t)
	}
	return gowebauthn.Credential{
		ID: p.ID, PublicKey: p.PublicKey, Transport: transports,
		AttestationType: attestationNone, AttestationFormat: attestationNone,
		Flags:         gowebauthn.CredentialFlags{UserPresent: true, BackupEligible: p.BackupEligible, BackupState: p.BackupState},
		Authenticator: gowebauthn.Authenticator{AAGUID: p.AAGUID, SignCount: p.SignCount},
	}
}

// toPasskey is a verified credential as access stores it. The account, name
// and times are the caller's to set.
func toPasskey(c *gowebauthn.Credential) *access.Passkey {
	transports := make([]string, len(c.Transport))
	for i, t := range c.Transport {
		transports[i] = string(t)
	}
	return &access.Passkey{
		ID: c.ID, PublicKey: c.PublicKey, SignCount: c.Authenticator.SignCount, AAGUID: c.Authenticator.AAGUID,
		Transports: transports, BackupEligible: c.Flags.BackupEligible, BackupState: c.Flags.BackupState,
	}
}
