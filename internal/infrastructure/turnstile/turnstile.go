package turnstile

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// SiteverifyURL is Cloudflare's token check.
const SiteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// timeout bounds one check: a person waits on it.
const timeout = 5 * time.Second

// maxToken is the longest token Cloudflare issues.
const maxToken = 2048

// Config is the widget's keys and where it may run.
type Config struct {
	// SiteKey is public (CADENZA_TURNSTILE_SITE_KEY); Secret is not
	// (CADENZA_TURNSTILE_SECRET). Both or the check is off.
	SiteKey, Secret string
	// Hostnames are the hosts the widget may have run on: the web app's,
	// and the server's own for its script-free invite page.
	Hostnames []string
	// URL is the siteverify address; empty means SiteverifyURL. Tests only.
	URL string
	// Client makes the call; nil means one that reaches only public
	// addresses, with a short timeout.
	Client *http.Client
	// Now is the clock for the used-token memory; nil means time.Now.
	Now func() time.Time
}

// Verifier checks tokens with Cloudflare.
type Verifier struct {
	c    Config
	used *usedTokens
}

// New returns a verifier; it is off unless both keys are set.
func New(c Config) *Verifier {
	if c.URL == "" {
		c.URL = SiteverifyURL
	}
	if c.Client == nil {
		c.Client = safedial.Client(safedial.Options{Timeout: timeout})
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Verifier{c: c, used: newUsedTokens()}
}

// SiteKey is the public key the widget needs, or "" when the check is off.
func (v *Verifier) SiteKey() string {
	if v == nil || v.c.SiteKey == "" || v.c.Secret == "" {
		return ""
	}
	return v.c.SiteKey
}

// answer is the part of siteverify's answer that matters.
type answer struct {
	Success  bool     `json:"success"`
	Hostname string   `json:"hostname"`
	Action   string   `json:"action"`
	Codes    []string `json:"error-codes"`
}

// Check verifies a token from the widget for action, from the person at
// remoteIP. Cloudflare accepts each token once and for five minutes. When
// Cloudflare can't be reached the request is refused (fail closed) with an
// error that says to try again.
func (v *Verifier) Check(ctx context.Context, token, remoteIP, action string) error {
	ctx, end := tracework.Start(ctx, "server.turnstile")
	defer end()
	if v.SiteKey() == "" {
		return nil
	}
	token = strings.TrimSpace(token)
	if token == "" || len(token) > maxToken {
		return errNotChecked()
	}
	form := url.Values{"secret": {v.c.Secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.c.URL, strings.NewReader(form.Encode()))
	if err != nil {
		return kernel.Internal(err, "build the human check")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := v.c.Client.Do(req)
	if err != nil {
		return errUnavailable(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errUnavailable(nil)
	}
	var a answer
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&a); err != nil {
		return errUnavailable(err)
	}
	if !a.Success {
		// Cloudflare's own failure says nothing about the person.
		if slices.Contains(a.Codes, "internal-error") {
			return errUnavailable(nil)
		}
		return errNotChecked()
	}
	// Cloudflare's test secrets answer for a dummy token with no action and
	// hostname example.com, so their answer can't be checked further.
	if !TestSecret(v.c.Secret) && (a.Action != action || !slices.ContainsFunc(v.c.Hostnames, func(h string) bool { return strings.EqualFold(h, a.Hostname) })) {
		return errNotChecked()
	}
	// Cloudflare may accept a token twice when the checks are close
	// together; the first one here wins.
	if !v.used.claim(token, v.c.Now()) {
		return errNotChecked()
	}
	return nil
}

// TestSecret reports whether secret is one of Cloudflare's test secrets
// (1x…AA always passes, 2x…AA always fails, 3x…AA reports a spent token),
// meant for staging: the server logs a warning when it uses one.
func TestSecret(secret string) bool {
	if len(secret) != 35 || secret[1] != 'x' || !strings.HasSuffix(secret, "AA") {
		return false
	}
	return strings.Trim(secret[2:33], "0") == "" && strings.ContainsRune("123", rune(secret[0]))
}

func errNotChecked() error {
	return kernel.Forbidden("this form needs the check that you're a person").
		WithFix("reload the page and let the check finish, then send it again")
}

func errUnavailable(cause error) error {
	e := kernel.Unavailable("the check that you're a person can't be reached right now")
	e.Err = cause
	return e.WithFix("try again in a minute")
}
