package oidc

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

// fakeProvider is an OpenID provider in-process: discovery, a key set and a
// token endpoint that answers every code with the next ID token it is given.
type fakeProvider struct {
	t   *testing.T
	srv *httptest.Server
	as  string // the issuer it says it is; empty means its own address

	mu       sync.Mutex
	keys     map[string]*rsa.PrivateKey // served in the key set
	jwksHits int
	idToken  string     // the token endpoint's next ID token
	lastForm url.Values // what the token endpoint was sent
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	f := &fakeProvider{t: t, keys: map[string]*rsa.PrivateKey{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", f.discovery)
	mux.HandleFunc("GET /jwks", f.jwks)
	mux.HandleFunc("POST /token", f.token)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	f.addKey("k1")
	return f
}

func (f *fakeProvider) issuer() string {
	if f.as != "" {
		return f.as
	}
	return f.srv.URL
}

func (f *fakeProvider) addKey(kid string) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		f.t.Fatal(err)
	}
	f.mu.Lock()
	f.keys[kid] = k
	f.mu.Unlock()
}

func (f *fakeProvider) removeKey(kid string) {
	f.mu.Lock()
	delete(f.keys, kid)
	f.mu.Unlock()
}

func (f *fakeProvider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{
		"issuer": f.issuer(), "authorization_endpoint": f.issuer() + "/auth", "token_endpoint": f.issuer() + "/token",
		"jwks_uri": f.issuer() + "/jwks", "id_token_signing_alg_values_supported": []string{"RS256"},
	})
}

func (f *fakeProvider) jwks(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jwksHits++
	set := jose.JSONWebKeySet{}
	for kid, k := range f.keys {
		set.Keys = append(set.Keys, jose.JSONWebKey{Key: &k.PublicKey, KeyID: kid, Algorithm: "RS256", Use: "sig"})
	}
	writeJSON(w, set)
}

func (f *fakeProvider) token(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.lastForm = r.PostForm
	tok := f.idToken
	f.mu.Unlock()
	writeJSON(w, map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 300, "id_token": tok})
}

// claims is a valid ID token's payload for client "cadenza", issued now.
func (f *fakeProvider) claims(now time.Time) map[string]any {
	return map[string]any{
		"iss": f.issuer(), "sub": "user-1", "aud": "cadenza", "nonce": "n-1",
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"email": "alice@acme.dev", "email_verified": true, "name": "Alice", "groups": []string{"/cadenza-admins", "staff"},
	}
}

// sign makes an ID token signed with key kid, or with signer when given.
func (f *fakeProvider) sign(kid string, claims map[string]any, signer *rsa.PrivateKey) string {
	f.t.Helper()
	if signer == nil {
		f.mu.Lock()
		signer = f.keys[kid]
		f.mu.Unlock()
	}
	s, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: signer},
		(&jose.SignerOptions{}).WithHeader(jose.HeaderKey("kid"), kid).WithType("JWT"))
	if err != nil {
		f.t.Fatal(err)
	}
	body, err := json.Marshal(claims)
	if err != nil {
		f.t.Fatal(err)
	}
	jws, err := s.Sign(body)
	if err != nil {
		f.t.Fatal(err)
	}
	out, err := jws.CompactSerialize()
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

// next sets the ID token the token endpoint answers with.
func (f *fakeProvider) next(tok string) {
	f.mu.Lock()
	f.idToken = tok
	f.mu.Unlock()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
