package publicpage

import (
	"context"
	"crypto/sha256"
	_ "embed" // the page template
	"encoding/base64"
	"html/template"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

//go:embed page.html
var pageHTML string

var page = template.Must(template.New("page").Parse(pageHTML))

// style is the pages' only CSS, allowed by its hash.
const style = `body{margin:0;font:1rem/1.55 system-ui,sans-serif;color:#1d1d1f;background:#fbfbf9}` +
	`main{max-width:46rem;margin:0 auto;padding:2rem 1.25rem 4rem}h1{font-size:1.6rem;line-height:1.25;margin:.25rem 0}` +
	`h2{font-size:1rem;margin:1.5rem 0 .25rem}.by,.meta{color:#6b6b70;font-size:.875rem;margin:0}` +
	`img{max-width:100%;height:auto;border:1px solid #e3e3e0;border-radius:.375rem}a{color:#2456c7}` +
	`pre,code{font:.875rem ui-monospace,monospace}button{font:inherit;padding:.5rem 1rem}` +
	`footer{margin-top:3rem;font-size:.875rem}footer a{color:#6b6b70}` +
	`@media (prefers-color-scheme:dark){body{color:#ececec;background:#151516}.by,.meta{color:#a0a0a6}a{color:#7ea6ff}` +
	`footer a{color:#a0a0a6}}`

// Deps are what the pages need.
type Deps struct {
	Sharing  *sharing.Service
	Access   *access.Service
	Accounts *account.Service
	Signin   *access.Signin
	Log      *slog.Logger
	// FileOrigins are where a copy's files may be served from: this server
	// and object storage, as scheme://host, or scheme://*.host for a bucket
	// addressed by subdomain. File links redirect only there.
	FileOrigins []string
	// AppURL is where people open the web app; a share request's page
	// links to Shared with you there.
	AppURL string
	// Cookie names the web session cookie.
	Cookie string
	// SigninCookie names the sign-in binding cookie for invite sign-up; the
	// API reads the same cookie when finishing the emailed link.
	SigninCookie string
	// SecureCookies sets the Secure flag (true when served over HTTPS).
	SecureCookies bool
	// PublicURL is this server's address, for the report link on public
	// copies; empty leaves the report form's address for the visitor to fill.
	PublicURL string
	// Human checks the invite form (Cloudflare Turnstile); nil or a check
	// with no site key is off.
	Human HumanCheck
	// ClientIP is the address a request came from, through the server's
	// trusted proxies; nil means the connection's address.
	ClientIP func(*http.Request) string
	// Clock is for the invite form's rate limit; nil means the system's.
	Clock kernel.Clock
}

// HumanCheck checks the proof a person sent a form. SiteKey is "" when off.
type HumanCheck interface {
	SiteKey() string
	Check(ctx context.Context, token, remoteIP, action string) error
}

// inviteAction is the Turnstile action the invite form's widget names.
const inviteAction = "invite"

// Pages serves the public pages.
type Pages struct {
	d   Deps
	csp string
	// humanCSP is csp with Cloudflare Turnstile's script and frame allowed,
	// for the one form that shows its widget.
	humanCSP string
	mux      *http.ServeMux
	// invites limits invite sign-ups per client address, before any email
	// or human check is attempted.
	invites *rateLimit
}

// New returns the pages' handler. Mount it at /p/, /s/, /invites/ and /invite/.
func New(d Deps) *Pages {
	sum := sha256.Sum256([]byte(style))
	base := "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'; img-src 'self' " +
		strings.Join(d.FileOrigins, " ") + "; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
	p := &Pages{d: d, mux: http.NewServeMux(), csp: base, invites: newRateLimit(invitesPerMinute),
		humanCSP: base + "; script-src " + turnstileOrigin + "; frame-src " + turnstileOrigin + "; connect-src " + turnstileOrigin}
	p.mux.HandleFunc("GET /p/{slug}", p.public)
	p.mux.HandleFunc("GET /p/{slug}/files/{sha}", p.publicFile)
	p.mux.HandleFunc("GET /s/{slug}", p.person)
	p.mux.HandleFunc("GET /s/{slug}/files/{sha}", p.personFile)
	p.mux.HandleFunc("GET /invites/stop", p.stopForm)
	p.mux.HandleFunc("POST /invites/stop", p.stop)
	p.mux.HandleFunc("POST /invites/claim", p.claim)
	p.mux.HandleFunc("GET /invites/{token}", p.inviteForm)
	p.mux.HandleFunc("GET /invite/{token}", p.accountInviteForm)
	p.mux.HandleFunc("POST /invite/accept", p.accountInviteAccept)
	return p
}

func (p *Pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", p.csp)
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Cache-Control", "no-store")
	p.mux.ServeHTTP(w, r)
}
