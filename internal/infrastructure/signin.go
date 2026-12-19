package infrastructure

import (
	"log/slog"
	"net/url"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/oidc"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/turnstile"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// NewHumanCheck checks Cloudflare Turnstile tokens from the web app's host,
// or the server's own (its invite page); it is off unless both keys are set.
func NewHumanCheck(s Settings) *turnstile.Verifier {
	var hosts []string
	for _, a := range []string{s.WebURL, s.PublicURL} {
		if u, err := url.Parse(a); err == nil && u.Hostname() != "" && !slices.Contains(hosts, u.Hostname()) {
			hosts = append(hosts, u.Hostname())
		}
	}
	return turnstile.New(turnstile.Config{SiteKey: s.TurnstileSiteKey, Secret: s.TurnstileSecret, Hostnames: hosts})
}

// NewSSO signs people in with their organisation's OpenID Connect provider.
// An admin chooses its issuer, so the client only reaches public addresses
// unless a trial allows this computer's own.
func NewSSO(s Settings) access.SSO {
	return oidc.New(oidc.Options{AllowHTTP: s.SSOAllowHTTP, AllowLoopback: s.SSOAllowLoopback})
}

// NewPasskeys checks passkeys for the web app's domain, or is nil (passkeys
// off) when that address has no domain name.
//
// The relying party is the host people open the web app on (CADENZA_WEB_URL,
// which defaults to the public URL): the browser runs the ceremony there and
// accepts only an RP ID that is that host or one of its parents. In split
// mode (web app on cadenza.example.com, API on cadenza-api.example.com) the
// API's host would be refused, and the parent domain would let every other
// site under it ask for these passkeys. The API's own origin stays allowed,
// for the web app it serves itself.
func NewPasskeys(s Settings, log *slog.Logger) (access.Passkeys, error) {
	web := s.WebURL
	if web == "" {
		web = s.PublicURL
	}
	u, err := url.Parse(web)
	if err != nil {
		return nil, err
	}
	pk, err := webauthn.New(webauthn.Config{RPID: u.Hostname(), RPName: "Cadenza", Origins: origins(web, s.PublicURL)})
	if err != nil {
		log.Info("passkeys are off: the web app's address has no domain name", "web_url", web)
		return nil, nil //nolint:nilerr // passkeys are optional: the server runs without them
	}
	return pk, nil
}

// origins are the origins (scheme://host[:port]) of the given addresses,
// without repeats.
func origins(urls ...string) []string {
	var out []string
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			continue
		}
		if o := u.Scheme + "://" + u.Host; !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}
