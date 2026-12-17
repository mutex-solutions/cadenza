package infrastructure

import (
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit/softauthn"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// In split mode the browser runs passkey ceremonies on the web app's host,
// so that host is the relying party, and a passkey made there signs in.
func TestPasskeysBelongToTheWebAppsHost(t *testing.T) {
	const web, api = "https://cadenza.example.com", "https://cadenza-api.example.com"
	pk, err := NewPasskeys(Settings{PublicURL: api, WebURL: web}, slog.New(slog.DiscardHandler))
	if err != nil || pk == nil {
		t.Fatalf("passkeys = %v, %v", pk, err)
	}
	u := access.PasskeyUser{Account: "o_1", Handle: []byte("o_1"), Name: "ana@example.com"}
	opts, state, err := pk.BeginRegistration(u)
	if err != nil {
		t.Fatal(err)
	}
	var o struct {
		RP struct {
			ID string `json:"id"`
		} `json:"rp"`
	}
	if err := json.Unmarshal(opts, &o); err != nil || o.RP.ID != "cadenza.example.com" {
		t.Fatalf("rp id = %q (%v), want the web app's host", o.RP.ID, err)
	}
	dev := softauthn.New()
	resp, err := dev.Create(opts, web)
	if err != nil {
		t.Fatal(err)
	}
	cred, err := pk.FinishRegistration(u, state, resp)
	if err != nil {
		t.Fatalf("a passkey made on the web app's origin was refused: %v", err)
	}
	u.Credentials = []access.Passkey{*cred}
	find := func([]byte, []byte) (access.PasskeyUser, error) { return u, nil }
	signIn := func(from string) error {
		options, state, err := pk.BeginLogin()
		if err != nil {
			t.Fatal(err)
		}
		resp, err := dev.Get(options, from)
		if err != nil {
			t.Fatal(err)
		}
		_, err = pk.FinishLogin(state, resp, find)
		return err
	}
	for _, from := range []string{web, api} {
		if err := signIn(from); err != nil {
			t.Errorf("signing in from %s: %v", from, err)
		}
	}
	if signIn("https://other.example.com") == nil {
		t.Error("another site under the same parent signed in")
	}
}

// A server that serves its own web app keeps the public URL's host.
func TestPasskeysDefaultToThePublicURL(t *testing.T) {
	pk, err := NewPasskeys(Settings{PublicURL: "https://cadenza.example.com"}, slog.New(slog.DiscardHandler))
	if err != nil || pk == nil {
		t.Fatalf("passkeys = %v, %v", pk, err)
	}
	opts, _, err := pk.BeginLogin()
	if err != nil {
		t.Fatal(err)
	}
	var o struct {
		RPID string `json:"rpId"`
	}
	if err := json.Unmarshal(opts, &o); err != nil || o.RPID != "cadenza.example.com" {
		t.Fatalf("rpId = %q (%v)", o.RPID, err)
	}
	if got := origins("https://a.example", "https://a.example/x", "http://b.example:8080", "%"); len(got) != 2 || got[1] != "http://b.example:8080" {
		t.Fatalf("origins = %v", got)
	}
}
