package webauthn

import (
	"encoding/json"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	gowebauthn "github.com/go-webauthn/webauthn/webauthn"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// Config is the relying party: this server as passkeys see it.
type Config struct {
	// RPID is the server's domain, e.g. "cadenza.example.com". Passkeys are
	// bound to it: changing it later makes every passkey unusable.
	RPID string
	// RPName is shown by the browser while creating a passkey.
	RPName string
	// Origins are the web origins allowed to use passkeys, e.g.
	// "https://cadenza.example.com".
	Origins []string
}

// Passkeys runs WebAuthn ceremonies for one relying party.
type Passkeys struct {
	w *gowebauthn.WebAuthn
}

var _ access.Passkeys = (*Passkeys)(nil)

// algorithms are the signature algorithms offered, in order of preference.
var algorithms = []webauthncose.COSEAlgorithmIdentifier{
	webauthncose.AlgES256, webauthncose.AlgEdDSA, webauthncose.AlgRS256,
}

// New returns Passkeys for cfg, or an error if the domain or origins are not usable.
func New(cfg Config) (*Passkeys, error) {
	name := cfg.RPName
	if name == "" {
		name = "Cadenza"
	}
	w, err := gowebauthn.New(&gowebauthn.Config{
		RPID: cfg.RPID, RPDisplayName: name, RPOrigins: cfg.Origins,
		AttestationPreference: protocol.PreferNoAttestation,
	})
	if err != nil {
		return nil, kernel.Invalid("passkeys can't be set up for %q: %v", cfg.RPID, err).
			WithFix("set the server's public URL to the https address people open, e.g. https://cadenza.example.com")
	}
	return &Passkeys{w: w}, nil
}

// BeginRegistration returns options for navigator.credentials.create: a
// discoverable passkey, user verification required, no attestation, and the
// account's existing passkeys excluded so one device isn't registered twice.
func (p *Passkeys) BeginRegistration(u access.PasskeyUser) (json.RawMessage, []byte, error) {
	params := make([]protocol.CredentialParameter, len(algorithms))
	for i, a := range algorithms {
		params[i] = protocol.CredentialParameter{Type: protocol.PublicKeyCredentialType, Algorithm: a}
	}
	user := newUser(u)
	creation, session, err := p.w.BeginRegistration(user,
		gowebauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{UserVerification: protocol.VerificationRequired}),
		gowebauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		gowebauthn.WithConveyancePreference(protocol.PreferNoAttestation),
		gowebauthn.WithCredentialParameters(params),
		gowebauthn.WithExclusions(gowebauthn.Credentials(user.creds).CredentialDescriptors()),
	)
	if err != nil {
		return nil, nil, kernel.Internal(err, "could not start adding a passkey")
	}
	return marshalCeremony(creation.Response, session)
}

// FinishRegistration verifies the browser's answer to BeginRegistration.
func (p *Passkeys) FinishRegistration(u access.PasskeyUser, state, response []byte) (*access.Passkey, error) {
	session, err := readState(state)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return nil, refused(err, "the passkey answer is not readable")
	}
	session.UserVerification = protocol.VerificationRequired
	cred, err := p.w.CreateCredential(newUser(u), *session, parsed)
	if err != nil {
		return nil, refused(err, "the new passkey could not be verified")
	}
	pk := toPasskey(cred)
	pk.Account = u.Account
	pk.RequireVerification = true
	return pk, nil
}

// marshalCeremony returns the options as the browser's parse*OptionsFromJSON
// takes them, and the state to keep until the ceremony finishes.
func marshalCeremony(options any, session *gowebauthn.SessionData) (json.RawMessage, []byte, error) {
	opts, err := json.Marshal(options)
	if err != nil {
		return nil, nil, kernel.Internal(err, "could not encode passkey options")
	}
	state, err := json.Marshal(session)
	if err != nil {
		return nil, nil, kernel.Internal(err, "could not encode passkey state")
	}
	return opts, state, nil
}

// readState decodes the state kept between the two halves of a ceremony.
func readState(state []byte) (*gowebauthn.SessionData, error) {
	var s gowebauthn.SessionData
	if err := json.Unmarshal(state, &s); err != nil || s.Challenge == "" {
		return nil, kernel.Invalid("this passkey attempt is not known").WithFix("start again")
	}
	return &s, nil
}

// refused is a ceremony the server could not verify. The cause stays in the
// log; the person only learns to try again.
func refused(err error, msg string) error {
	e := kernel.Unauthorized("%s", msg).WithFix("try again; if it keeps failing, sign in another way")
	e.Err = err
	return e
}
