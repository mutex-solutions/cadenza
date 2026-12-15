// Package softauthn is a software passkey authenticator for tests: it answers
// the options a server sends to navigator.credentials.create and .get the way
// a browser and a platform authenticator would, with ES256 keys held in
// memory. Options let a test tamper with an answer (another challenge, an
// old counter) to check that the server refuses it.
package softauthn

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

// Authenticator flags (WebAuthn §6.1).
const (
	flagUP = 0x01 // user present
	flagUV = 0x04 // user verified
	flagBE = 0x08 // backup eligible
	flagBS = 0x10 // backed up
	flagAT = 0x40 // attested credential data included
)

// ErrExcluded is Create's answer when the server excluded a credential this
// authenticator holds (the browser's InvalidStateError).
var ErrExcluded = errors.New("softauthn: this authenticator already holds an excluded credential")

// ErrNoCredential is Get's answer when no credential matches the options.
var ErrNoCredential = errors.New("softauthn: no credential for this relying party")

// Authenticator holds passkeys. The zero value is not usable; call New.
type Authenticator struct {
	// Synced makes new passkeys backup eligible and backed up, like a
	// passkey in a password manager that syncs.
	Synced bool

	mu    sync.Mutex
	creds []*credential
}

type credential struct {
	id      []byte
	rpID    string
	user    []byte
	key     *ecdsa.PrivateKey
	counter uint32
	synced  bool
}

// New returns an empty authenticator.
func New() *Authenticator { return &Authenticator{} }

// Option changes one answer, to test that the server refuses it.
type Option func(*answer)

type answer struct {
	challenge  []byte
	counter    *uint32
	credential []byte
}

// WithChallenge signs this challenge instead of the one in the options.
func WithChallenge(c []byte) Option { return func(a *answer) { a.challenge = c } }

// WithCounter reports this signature counter instead of the next one; the
// stored counter does not move.
func WithCounter(n uint32) Option { return func(a *answer) { a.counter = &n } }

// WithCredential answers with this credential instead of the newest match.
func WithCredential(id []byte) Option { return func(a *answer) { a.credential = id } }

// Counter is a credential's current signature counter.
func (a *Authenticator) Counter(id []byte) uint32 {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range a.creds {
		if string(c.id) == string(id) {
			return c.counter
		}
	}
	return 0
}

// Create answers navigator.credentials.create options (the JSON of
// PublicKeyCredentialCreationOptions) from origin, with a "none" attestation.
func (a *Authenticator) Create(options []byte, origin string, opts ...Option) ([]byte, error) {
	var o creationOptions
	if err := json.Unmarshal(options, &o); err != nil {
		return nil, fmt.Errorf("softauthn: creation options: %w", err)
	}
	ans := apply(o.Challenge, opts)
	rpID := o.RP.ID
	if rpID == "" {
		rpID = hostOf(origin)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.holdsAny(rpID, o.Exclude) {
		return nil, ErrExcluded
	}
	c, err := newCredential(rpID, o.User.ID, a.Synced)
	if err != nil {
		return nil, err
	}
	a.creds = append(a.creds, c)
	clientData := clientDataJSON("webauthn.create", ans.challenge, origin)
	attObj := attestationNone(c.authData(flagAT, c.attestedData()))
	return json.Marshal(publicKeyCredential{
		ID: b64(c.id), RawID: b64(c.id), Type: "public-key", Attachment: "platform", Extensions: struct{}{},
		Response: response{ClientDataJSON: b64(clientData), AttestationObject: b64(attObj), Transports: []string{"internal"}},
	})
}

// Get answers navigator.credentials.get options (the JSON of
// PublicKeyCredentialRequestOptions) from origin with an assertion signed by
// the newest matching credential, and moves its counter on.
func (a *Authenticator) Get(options []byte, origin string, opts ...Option) ([]byte, error) {
	var o requestOptions
	if err := json.Unmarshal(options, &o); err != nil {
		return nil, fmt.Errorf("softauthn: request options: %w", err)
	}
	ans := apply(o.Challenge, opts)
	rpID := o.RPID
	if rpID == "" {
		rpID = hostOf(origin)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.pick(rpID, o.Allow, ans.credential)
	if c == nil {
		return nil, ErrNoCredential
	}
	counter := c.counter + 1
	if ans.counter != nil {
		counter = *ans.counter
	} else {
		c.counter = counter
	}
	authData := c.authDataAt(counter, 0, nil)
	clientData := clientDataJSON("webauthn.get", ans.challenge, origin)
	digest := sha256.Sum256(append(append([]byte{}, authData...), sha(clientData)...))
	sig, err := ecdsa.SignASN1(rand.Reader, c.key, digest[:])
	if err != nil {
		return nil, fmt.Errorf("softauthn: sign: %w", err)
	}
	return json.Marshal(publicKeyCredential{
		ID: b64(c.id), RawID: b64(c.id), Type: "public-key", Attachment: "platform", Extensions: struct{}{},
		Response: response{ClientDataJSON: b64(clientData), AuthenticatorData: b64(authData), Signature: b64(sig), UserHandle: b64(c.user)},
	})
}

func apply(challenge b64url, opts []Option) *answer {
	ans := &answer{challenge: challenge}
	for _, o := range opts {
		o(ans)
	}
	return ans
}

// holdsAny reports whether one of the descriptors names a credential held here.
func (a *Authenticator) holdsAny(rpID string, ds []descriptor) bool {
	for _, d := range ds {
		for _, c := range a.creds {
			if c.rpID == rpID && string(c.id) == string(d.ID) {
				return true
			}
		}
	}
	return false
}

// pick is the credential to answer with: the one asked for, else the newest
// for rpID that the allow list (if any) names.
func (a *Authenticator) pick(rpID string, allow []descriptor, want []byte) *credential {
	for i := len(a.creds) - 1; i >= 0; i-- {
		c := a.creds[i]
		if c.rpID != rpID || (want != nil && string(c.id) != string(want)) {
			continue
		}
		if len(allow) == 0 || named(allow, c.id) {
			return c
		}
	}
	return nil
}

func named(ds []descriptor, id []byte) bool {
	for _, d := range ds {
		if string(d.ID) == string(id) {
			return true
		}
	}
	return false
}

func newCredential(rpID string, user []byte, synced bool) (*credential, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("softauthn: key: %w", err)
	}
	id := make([]byte, 32)
	if _, err := rand.Read(id); err != nil {
		return nil, fmt.Errorf("softauthn: credential id: %w", err)
	}
	return &credential{id: id, rpID: rpID, user: user, key: key, synced: synced}, nil
}

// attestedData is the AAGUID (zero), the credential id and its public key.
func (c *credential) attestedData() []byte {
	point, err := c.key.PublicKey.Bytes()
	if err != nil {
		panic("softauthn: P-256 key without a point: " + err.Error())
	}
	out := make([]byte, 16, 16+2+len(c.id)+80)
	out = binary.BigEndian.AppendUint16(out, uint16(len(c.id))) //nolint:gosec // ids are 32 bytes
	out = append(out, c.id...)
	return append(out, coseES256(point)...)
}

func (c *credential) authData(extra byte, attested []byte) []byte {
	return c.authDataAt(c.counter, extra, attested)
}

// authDataAt is the authenticator data: the relying party's hash, the flags,
// the counter and any attested credential data.
func (c *credential) authDataAt(counter uint32, extra byte, attested []byte) []byte {
	flags := byte(flagUP|flagUV) | extra
	if c.synced {
		flags |= flagBE | flagBS
	}
	out := append(sha([]byte(c.rpID)), flags)
	out = binary.BigEndian.AppendUint32(out, counter)
	return append(out, attested...)
}

func clientDataJSON(typ string, challenge []byte, origin string) []byte {
	b, err := json.Marshal(map[string]any{
		"type": typ, "challenge": base64.RawURLEncoding.EncodeToString(challenge), "origin": origin, "crossOrigin": false,
	})
	if err != nil {
		panic("softauthn: client data: " + err.Error())
	}
	return b
}

func sha(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}
