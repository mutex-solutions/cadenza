package webauthn_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/softauthn"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const origin = "https://cadenza.example.com"

func newPasskeys(t *testing.T) *webauthn.Passkeys {
	t.Helper()
	p, err := webauthn.New(webauthn.Config{RPID: "cadenza.example.com", RPName: "Cadenza", Origins: []string{origin}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func owner() access.PasskeyUser {
	return access.PasskeyUser{Account: "o_1", Handle: []byte("o_1"), Name: "long@example.com"}
}

// register adds a passkey to u on dev and returns it.
func register(t *testing.T, p *webauthn.Passkeys, dev *softauthn.Authenticator, u access.PasskeyUser) *access.Passkey {
	t.Helper()
	opts, state, err := p.BeginRegistration(u)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := dev.Create(opts, origin)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := p.FinishRegistration(u, state, resp)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	return pk
}

// finder answers FinishLogin's lookup from one account.
func finder(u access.PasskeyUser) func(handle, id []byte) (access.PasskeyUser, error) {
	return func(handle, _ []byte) (access.PasskeyUser, error) {
		if string(handle) != string(u.Handle) {
			return access.PasskeyUser{}, kernel.NotFound("no such account")
		}
		return u, nil
	}
}

// login runs a login ceremony with dev answering via opts.
func login(t *testing.T, p *webauthn.Passkeys, dev *softauthn.Authenticator, u access.PasskeyUser, from string, opts ...softauthn.Option) (*access.Passkey, error) {
	t.Helper()
	options, state, err := p.BeginLogin()
	if err != nil {
		t.Fatal(err)
	}
	resp, err := dev.Get(options, from, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return p.FinishLogin(state, resp, finder(u))
}

func TestRegisterThenLogIn(t *testing.T) {
	p, dev := newPasskeys(t), softauthn.New()
	dev.Synced = true
	u := owner()
	pk := register(t, p, dev, u)
	if pk.Account != u.Account || len(pk.ID) == 0 || len(pk.PublicKey) == 0 || !pk.BackupEligible || !pk.BackupState {
		t.Fatalf("registered passkey = %+v", pk)
	}
	pk.Name = "Laptop"
	u.Credentials = []access.Passkey{*pk}
	got, err := login(t, p, dev, u, origin)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if string(got.ID) != string(pk.ID) || got.Account != u.Account || got.SignCount != 1 || got.Name != "Laptop" {
		t.Fatalf("login passkey = %+v", got)
	}
}

func TestRegistrationOptions(t *testing.T) {
	p, dev := newPasskeys(t), softauthn.New()
	u := owner()
	pk := register(t, p, dev, u)
	u.Credentials = []access.Passkey{*pk}
	opts, _, err := p.BeginRegistration(u)
	if err != nil {
		t.Fatal(err)
	}
	var o struct {
		RP      struct{ ID string }
		Exclude []struct{ ID string } `json:"excludeCredentials"`
		Params  []struct{ Alg int }   `json:"pubKeyCredParams"`
		Sel     struct {
			ResidentKey      string `json:"residentKey"`
			UserVerification string `json:"userVerification"`
		} `json:"authenticatorSelection"`
		Attestation string `json:"attestation"`
	}
	if err := json.Unmarshal(opts, &o); err != nil {
		t.Fatal(err)
	}
	if o.RP.ID != "cadenza.example.com" || len(o.Exclude) != 1 || o.Sel.ResidentKey != "required" ||
		o.Sel.UserVerification != "required" || len(o.Params) != 3 || o.Params[0].Alg != -7 {
		t.Fatalf("options = %s", opts)
	}
	if o.Attestation != "" && o.Attestation != "none" {
		t.Fatalf("attestation = %q", o.Attestation)
	}
	if _, err := dev.Create(opts, origin); !errors.Is(err, softauthn.ErrExcluded) {
		t.Fatalf("second passkey on the same device: %v, want excluded", err)
	}
}

func TestLoginRefusals(t *testing.T) {
	p, dev := newPasskeys(t), softauthn.New()
	u := owner()
	pk := register(t, p, dev, u)
	u.Credentials = []access.Passkey{*pk}
	if _, err := login(t, p, dev, u, origin); err != nil {
		t.Fatal(err)
	}
	pk.SignCount = dev.Counter(pk.ID)
	u.Credentials = []access.Passkey{*pk}

	cases := []struct {
		name string
		from string
		opts []softauthn.Option
		user access.PasskeyUser
	}{
		{"wrong origin", "https://evil.example.net", nil, u},
		{"wrong challenge", origin, []softauthn.Option{softauthn.WithChallenge([]byte("another ceremony's challenge"))}, u},
		{"counter went backwards", origin, []softauthn.Option{softauthn.WithCounter(pk.SignCount - 1)}, u},
		{"replayed counter", origin, []softauthn.Option{softauthn.WithCounter(pk.SignCount)}, u},
		{"unknown credential", origin, nil, access.PasskeyUser{Account: u.Account, Handle: u.Handle, Name: u.Name}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := login(t, p, dev, c.user, c.from, c.opts...)
			if !kernel.Is(err, kernel.KindUnauthorized) {
				t.Fatalf("err = %v, want unauthorized", err)
			}
			// The fix names a place that exists in both apps' Settings.
			var ke *kernel.Error
			if c.name == "counter went backwards" && (!errors.As(err, &ke) || !strings.Contains(ke.Fix, "your passkeys in Settings")) {
				t.Fatalf("the fix must point to the passkeys in Settings: %v", err)
			}
		})
	}
}

func TestStateFromAnotherCeremony(t *testing.T) {
	p, dev := newPasskeys(t), softauthn.New()
	u := owner()
	u.Credentials = []access.Passkey{*register(t, p, dev, u)}
	_, otherState, err := p.BeginLogin()
	if err != nil {
		t.Fatal(err)
	}
	options, _, err := p.BeginLogin()
	if err != nil {
		t.Fatal(err)
	}
	resp, err := dev.Get(options, origin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.FinishLogin(otherState, resp, finder(u)); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("err = %v, want unauthorized", err)
	}
	if _, err := p.FinishLogin([]byte("not state"), resp, finder(u)); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("bad state: err = %v, want invalid", err)
	}
}

func TestRegistrationRefusals(t *testing.T) {
	p, dev := newPasskeys(t), softauthn.New()
	u := owner()
	opts, state, err := p.BeginRegistration(u)
	if err != nil {
		t.Fatal(err)
	}
	wrongOrigin, err := dev.Create(opts, "https://evil.example.net")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.FinishRegistration(u, state, wrongOrigin); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("wrong origin: %v", err)
	}
	other := access.PasskeyUser{Account: "o_2", Handle: []byte("o_2"), Name: "mai@example.com"}
	resp, err := softauthn.New().Create(opts, origin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.FinishRegistration(other, state, resp); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("another account's ceremony: %v", err)
	}
}

func TestAuthenticatorThatDoesNotCount(t *testing.T) {
	p, dev := newPasskeys(t), softauthn.New()
	u := owner()
	u.Credentials = []access.Passkey{*register(t, p, dev, u)}
	for range 2 {
		got, err := login(t, p, dev, u, origin, softauthn.WithCounter(0))
		if err != nil || got.SignCount != 0 {
			t.Fatalf("counter 0: %+v, %v", got, err)
		}
	}
}

func TestNewRefusesBadConfig(t *testing.T) {
	if _, err := webauthn.New(webauthn.Config{RPID: "cadenza.example.com"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("no origins: %v", err)
	}
}

func TestVerificationRequired(t *testing.T) {
	p, dev, u := newPasskeys(t), softauthn.New(), owner()
	u.Credentials = []access.Passkey{*register(t, p, dev, u)}
	dev.PresenceOnly = true
	if _, err := login(t, p, dev, u, origin); err == nil {
		t.Error("accepted presence alone at sign-in")
	}
	u.Credentials[0].RequireVerification = false
	if _, err := login(t, p, dev, u, origin); err != nil {
		t.Fatalf("older key: %v", err)
	}
	other := softauthn.New()
	other.PresenceOnly = true
	opts, state, err := p.BeginRegistration(u)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := other.Create(opts, origin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.FinishRegistration(u, state, resp); err == nil {
		t.Error("accepted presence alone at registration")
	}
}
