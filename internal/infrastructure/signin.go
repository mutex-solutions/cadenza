package infrastructure

import (
	"log/slog"
	"net/url"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/oidc"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// NewSSO signs people in with their organisation's OpenID Connect provider.
// An admin chooses its issuer, so the client only reaches public addresses
// unless a trial allows this computer's own.
func NewSSO(s Settings) access.SSO {
	return oidc.New(oidc.Options{AllowHTTP: s.SSOAllowHTTP, AllowLoopback: s.SSOAllowLoopback})
}

// NewPasskeys checks passkeys for the public URL's domain, or is nil (passkeys
// off) when the URL has no domain name.
func NewPasskeys(s Settings, log *slog.Logger) (access.Passkeys, error) {
	u, err := url.Parse(s.PublicURL)
	if err != nil {
		return nil, err
	}
	pk, err := webauthn.New(webauthn.Config{RPID: u.Hostname(), RPName: "Cadenza", Origins: []string{s.PublicURL}})
	if err != nil {
		log.Info("passkeys are off: the public URL has no domain name", "public_url", s.PublicURL)
		return nil, nil //nolint:nilerr // passkeys are optional: the server runs without them
	}
	return pk, nil
}
