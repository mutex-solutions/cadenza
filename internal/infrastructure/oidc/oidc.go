package oidc

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// Defaults for Options left zero.
const (
	DefaultTimeout      = 10 * time.Second
	DefaultDiscoveryTTL = time.Hour
)

// scopes asks for the ID token and the person's email and name.
var scopes = []string{gooidc.ScopeOpenID, "email", "profile"}

var _ access.SSO = (*SSO)(nil)

// Options configures the adapter.
type Options struct {
	// Client makes every request to providers. Nil means a safedial client
	// with DefaultTimeout: only public addresses, unless AllowLoopback.
	Client *http.Client
	// AllowHTTP accepts issuers on plain http: only for tests and a local
	// Keycloak. Real providers are always https.
	AllowHTTP bool
	// AllowLoopback also accepts providers on this computer's own
	// addresses: only for tests and trials with every server on one machine.
	AllowLoopback bool
	// DiscoveryTTL is how long an issuer's discovery document is kept.
	DiscoveryTTL time.Duration
	// Now is the clock for token expiry and the cache. Nil means time.Now.
	Now func() time.Time
}

// SSO is the OpenID Connect adapter.
type SSO struct {
	client    *http.Client
	allowHTTP bool
	now       func() time.Time
	providers *providerCache
}

// New returns the adapter.
func New(o Options) *SSO {
	if o.Client == nil {
		o.Client = safedial.Client(safedial.Options{Timeout: DefaultTimeout, AllowLoopback: o.AllowLoopback})
	}
	if o.DiscoveryTTL <= 0 {
		o.DiscoveryTTL = DefaultDiscoveryTTL
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &SSO{client: o.Client, allowHTTP: o.AllowHTTP, now: o.Now,
		providers: newProviderCache(o.Client, o.DiscoveryTTL, o.Now)}
}

// AuthURL is the provider's authorization endpoint for one sign-in attempt.
func (s *SSO) AuthURL(ctx context.Context, c access.SSOConfig, r access.SSORequest) (string, error) {
	if r.State == "" || r.Nonce == "" || r.CodeChallenge == "" {
		return "", kernel.Invalid("an SSO sign-in needs a state, a nonce and a PKCE challenge")
	}
	p, err := s.provider(ctx, c)
	if err != nil {
		return "", err
	}
	return s.oauth(p, c, r.RedirectURI).AuthCodeURL(r.State,
		gooidc.Nonce(r.Nonce),
		oauth2.SetAuthURLParam("code_challenge", r.CodeChallenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256")), nil
}

// Exchange redeems the code and returns the checked ID token's claims.
func (s *SSO) Exchange(ctx context.Context, c access.SSOConfig, code, verifier, redirectURI string) (*access.SSOClaims, error) {
	ctx, end := tracework.Start(ctx, "server.oidc")
	defer end()
	p, err := s.provider(ctx, c)
	if err != nil {
		return nil, err
	}
	tok, err := s.oauth(p, c, redirectURI).Exchange(s.withClient(ctx), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, signInFailed("the provider refused the sign-in code", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return nil, signInFailed("the provider sent no ID token", nil)
	}
	return s.verify(ctx, p, c.ClientID, raw)
}

// verify checks the ID token and reads its claims.
func (s *SSO) verify(ctx context.Context, p *gooidc.Provider, clientID, raw string) (*access.SSOClaims, error) {
	v := p.Verifier(&gooidc.Config{ClientID: clientID, Now: s.now})
	idt, err := v.Verify(s.withClient(ctx), raw)
	if err != nil {
		return nil, signInFailed("the provider's ID token did not pass its checks", err)
	}
	var cl idClaims
	if err := idt.Claims(&cl); err != nil {
		return nil, signInFailed("the provider's ID token could not be read", err)
	}
	return &access.SSOClaims{Issuer: idt.Issuer, Subject: idt.Subject, Nonce: idt.Nonce, Email: cl.Email,
		EmailVerified: bool(cl.EmailVerified), Name: cl.Name, Username: cl.Username, Groups: groupNames(cl.Groups),
		HostedDomain: cl.hostedDomain(), Expiry: idt.Expiry}, nil
}

func (s *SSO) oauth(p *gooidc.Provider, c access.SSOConfig, redirectURI string) *oauth2.Config {
	return &oauth2.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, Endpoint: p.Endpoint(),
		RedirectURL: redirectURI, Scopes: scopes}
}

// provider returns the issuer's discovered provider, refusing plain http.
func (s *SSO) provider(ctx context.Context, c access.SSOConfig) (*gooidc.Provider, error) {
	if !s.issuerAllowed(c.Issuer) {
		return nil, kernel.Invalid("the SSO issuer must be an https address").
			WithFix("use the provider's https issuer URL, e.g. https://id.example.com/realms/acme")
	}
	return s.providers.get(s.withClient(ctx), c.Issuer)
}

// issuerAllowed reports whether an issuer's scheme is acceptable: https, or
// http when AllowHTTP is set.
func (s *SSO) issuerAllowed(issuer string) bool {
	if strings.HasPrefix(issuer, "https://") {
		return true
	}
	return s.allowHTTP && strings.HasPrefix(issuer, "http://")
}

// withClient makes go-oidc and oauth2 use the adapter's HTTP client.
func (s *SSO) withClient(ctx context.Context) context.Context {
	return gooidc.ClientContext(ctx, s.client)
}

// signInFailed is a failed SSO sign-in; the cause stays in the logs.
func signInFailed(msg string, cause error) error {
	e := kernel.Unauthorized("SSO sign-in failed: %s", msg).WithFix("try signing in again; if it keeps failing, ask your admin to check the SSO settings").
		WithReason(kernel.ReasonSSOFailed)
	e.Err = cause
	return forLog(e)
}

// answer is where the libraries' errors go on with what the provider wrote:
// after its status, its error code, or their own word that they can't read it.
var answer = regexp.MustCompile(`(?s)(\b[1-5]\d\d )\S.*|(oauth2: "[a-z_]{1,64}").*|(oauth2: )".*|(failed to decode ).*`)

// forLog is e, which the log gives without the provider's own words.
func forLog(e *kernel.Error) error {
	return e.ForLog("%s", answer.ReplaceAllString(e.Error(), "$1$2$3$4…"))
}
