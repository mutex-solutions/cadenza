package webauthn

import (
	"encoding/json"

	"github.com/go-webauthn/webauthn/protocol"
	gowebauthn "github.com/go-webauthn/webauthn/webauthn"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// BeginLogin returns options for navigator.credentials.get that any passkey
// of this server answers: the browser offers the person's passkeys, and the
// answer names its account (discoverable login).
func (p *Passkeys) BeginLogin() (json.RawMessage, []byte, error) {
	// Discovery must also offer older keys. Enforce the registered policy on the signed response below.
	assertion, session, err := p.w.BeginDiscoverableLogin(gowebauthn.WithUserVerification(protocol.VerificationPreferred))
	if err != nil {
		return nil, nil, kernel.Internal(err, "could not start signing in with a passkey")
	}
	return marshalCeremony(assertion.Response, session)
}

// FinishLogin verifies the browser's answer to BeginLogin. find maps the
// answer's user handle and credential id to the account that registered it.
// A signature counter that did not move forward (a cloned authenticator, or a
// replayed answer) is refused; authenticators that don't count report 0
// every time, which is fine.
func (p *Passkeys) FinishLogin(state, response []byte, find func(userHandle, credentialID []byte) (access.PasskeyUser, error)) (*access.Passkey, error) {
	session, err := readState(state)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return nil, refused(err, "the passkey answer is not readable")
	}
	var account access.PasskeyUser
	handler := func(rawID, userHandle []byte) (gowebauthn.User, error) {
		u, err := find(userHandle, rawID)
		if err != nil {
			return nil, err
		}
		account = u
		return newUser(u), nil
	}
	_, cred, err := p.w.ValidatePasskeyLogin(handler, *session, parsed)
	if err != nil {
		return nil, refused(err, "this passkey could not be verified")
	}
	if cred.Authenticator.CloneWarning {
		return nil, kernel.Unauthorized("this passkey's counter went backwards, so it may have been copied").
			WithFix("sign in another way, then remove this passkey from your passkeys in Settings")
	}
	pk := toPasskey(cred)
	pk.Account = account.Account
	stored := storedPasskey(account, cred.ID)
	if stored == nil || (stored.RequireVerification && !parsed.Response.AuthenticatorData.Flags.HasUserVerified()) {
		return nil, kernel.Unauthorized("this passkey needs a PIN or biometric check").WithFix("verify on your device or sign in another way")
	}
	pk.Name, pk.CreatedAt, pk.RequireVerification = stored.Name, stored.CreatedAt, stored.RequireVerification
	return pk, nil
}

// storedPasskey is the account's stored passkey with this credential id, if any.
func storedPasskey(u access.PasskeyUser, id []byte) *access.Passkey {
	for i := range u.Credentials {
		if string(u.Credentials[i].ID) == string(id) {
			return &u.Credentials[i]
		}
	}
	return nil
}
