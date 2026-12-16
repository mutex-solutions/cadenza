package infrastructure

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// An SSO provider's address is chosen by an admin: the server reaches it
// only on a public address, unless a trial allows this computer's own.
func TestSSOProviderMustBePublic(t *testing.T) {
	var hits atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"issuer":%q,"authorization_endpoint":%q,"token_endpoint":%q,"jwks_uri":%q,
			"id_token_signing_alg_values_supported":["RS256"]}`, srv.URL, srv.URL+"/auth", srv.URL+"/token", srv.URL+"/jwks")
	}))
	defer srv.Close()
	cfg := access.SSOConfig{Issuer: srv.URL, ClientID: "cadenza", ClientSecret: "s"}
	req := access.SSORequest{State: "s", Nonce: "n", CodeChallenge: "c", RedirectURI: "https://cadenza.test/auth/sso/callback"}
	if _, err := NewSSO(Settings{SSOAllowHTTP: true}).AuthURL(context.Background(), cfg, req); err == nil || hits.Load() != 0 {
		t.Fatalf("an SSO provider on this computer was reached: %v (%d hits)", err, hits.Load())
	}
	if _, err := NewSSO(Settings{SSOAllowHTTP: true, SSOAllowLoopback: true}).AuthURL(context.Background(), cfg, req); err != nil || hits.Load() == 0 {
		t.Fatalf("with the trial setting, a local provider works: %v (%d hits)", err, hits.Load())
	}
}
