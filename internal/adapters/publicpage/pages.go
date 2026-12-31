package publicpage

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/webapp"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// style is the pages' only CSS, allowed by its hash. Its colours are the
// app's default scheme (Cadenza, light and dark), set as the --cz-*
// variables the viewer reads, so a copy reads as it does in the app; the
// rest styles the script-free drawing the viewer replaces.
const style = `:root{color-scheme:light dark;--bg:#f4f4f5;--sheet:#fff;--ink:#0c0c0e;--text2:#45454b;--muted:#6a6a72;` +
	`--line:#dcdcdf;--surface:#f2f2f3;--link:#4c30db;--pencil:#5b3df5;--good:#1b6e3f;--bad:#b3261e;--warn:#8a5700;--a1:#b4530b;--a3:#2563eb;` +
	`--mono:ui-monospace,SFMono-Regular,Consolas,monospace}` +
	`@media (prefers-color-scheme:dark){:root{--bg:#09090b;--sheet:#111114;--ink:#e9e9ee;--text2:#a6a6b0;--muted:#8a8a95;` +
	`--line:#2e2e33;--surface:#1a1a1e;--link:#b6a8ff;--pencil:#a594ff;--good:#59c48b;--bad:#f2766e;--warn:#e3a84e;--a1:#f0a35e;--a3:#7da7ff}` +
	// The dark mode of the drawing editor: only the light picture can be shown here, since a vector file is never served as one.
	`.drawn img,img.drawn{filter:invert(93%) hue-rotate(180deg);outline-color:#dcdcdf}}` +
	`body{margin:0;overflow-wrap:break-word;font:1rem/1.6 system-ui,-apple-system,"Segoe UI",sans-serif;color:var(--ink);background:var(--bg);` +
	`--cz-bg:var(--sheet);--cz-page:var(--bg);--cz-surface:var(--surface);--cz-line:var(--line);--cz-text:var(--ink);--cz-muted:var(--muted);` +
	`--cz-accent:var(--link);--cz-good:var(--good);--cz-bad:var(--bad);--cz-warn:var(--warn);--cz-a1:var(--a1);--cz-a2:var(--good);--cz-a3:var(--a3);--cz-mono:var(--mono)}` +
	`main{max-width:46rem;margin:0 auto;padding:2rem 1.25rem 4rem}h1{font-size:1.6rem;line-height:1.25;margin:.25rem 0}` +
	`.door{max-width:23.75rem}.mark{display:flex;align-items:center;gap:.5rem;margin:0 0 1.25rem;font-weight:600}` +
	`.mark::before{content:"";width:.75rem;height:.75rem;border-radius:.1875rem;background:var(--pencil)}` +
	`a:focus-visible,button:focus-visible{outline:2px solid var(--pencil);outline-offset:2px}` +
	`h2{font-size:1rem;margin:1.5rem 0 .25rem}h3{font-size:.95rem;margin:0 0 .6rem}h4{margin:.5rem 0 .25rem}.slot>h2{font-size:.95rem;margin:0 0 .6rem}.choice>h3{font-size:1rem;margin:.5rem 0 .25rem}` +
	`.by,.meta{color:var(--muted);font-size:.875rem;margin:0}header{margin-bottom:1.25rem}` +
	`.summary{color:var(--text2);margin:0 0 1.5rem}` +
	`img{max-width:100%;height:auto;outline:1px solid var(--line);outline-offset:-1px;border-radius:.5rem}video{display:block;max-width:100%;max-height:70vh;border-radius:.5rem}a{color:var(--link)}` +
	`pre,code{font:.85rem/1.5 var(--mono)}pre{background:var(--surface);border:1px solid var(--line);border-radius:.6rem;` +
	`padding:.75rem;overflow:auto;white-space:pre}blockquote{margin:1rem 0}.part,.slot{margin:0 0 1.75rem}` +
	`.page{border-top:1px solid var(--line);margin-top:2rem}.page>h2{font-size:1.25rem;margin:1.25rem 0 1rem}summary{cursor:pointer;font-weight:600;margin:0 0 .6rem}` +
	`.callout{background:var(--surface);border-radius:.6rem;padding:.75rem .9rem}.tone-success{color:var(--good)}` +
	`.tone-warning{color:var(--warn)}.tone-danger{color:var(--bad)}.md>:first-child{margin-top:0}.md>:last-child{margin-bottom:0}` +
	`.checklist{list-style:none;padding:0}.checklist li{display:flex;gap:.5rem}.checklist .md{min-width:0}` +
	// A task list as the app draws it (the viewer's styles): no dot, the box at the text's left edge, wrapped lines under the text.
	`li:has(>input,>p>input){list-style:none;padding-left:1.6em}ul:has(>li>input,>li>p>input){padding-left:0}` +
	`ul:has(>li>input,>li>p>input)>li:not(:has(>input,>p>input)){margin-left:1.6em}` +
	`li input{appearance:none;box-sizing:border-box;float:left;width:1.1em;height:1.1em;margin:.25em .5em 0 -1.6em;` +
	`border:1.5px solid var(--muted);border-radius:.2em;font:inherit;opacity:1}` +
	`li input:checked{forced-color-adjust:none;border-color:transparent;background:var(--pencil)}` +
	`li input:checked::before{content:"";display:block;height:100%;background:var(--bg);clip-path:polygon(16% 50%,28% 38%,43% 54%,73% 20%,85% 32%,43% 78%)}` +
	`li:has(>input:checked):not(:has(ul,ol)){color:var(--muted);text-decoration:line-through}` +
	`.metrics{display:grid;grid-template-columns:repeat(auto-fill,minmax(9rem,1fr));gap:.75rem;margin:0}` +
	`.metric{border:1px solid var(--line);border-radius:.6rem;padding:.6rem .75rem;background:var(--sheet)}` +
	`.metric dt{font-size:.8rem;color:var(--muted)}.metric dd{margin:0}.metric .value{font:600 1.25rem var(--mono)}` +
	`.metric .unit,.metric .before{color:var(--muted);font-size:.8rem}` +
	`.table>.cz-md-scroll{margin:0}.table{overflow-x:auto;border:1px solid var(--line);border-radius:.6rem}table{border-collapse:collapse;width:100%;` +
	`font:.8rem/1.5 var(--mono)}th,td{padding:.5rem .75rem;border-bottom:1px solid var(--line);text-align:left}` +
	`th{background:var(--surface);color:var(--muted);font-weight:500}figure{margin:0 0 .75rem}figcaption{color:var(--muted);font-size:.85rem}` +
	`.choice{border:1px solid var(--line);border-radius:.6rem;padding:.6rem .9rem;margin:0 0 .75rem}` +
	`form{display:grid;gap:.625rem;max-width:23.75rem;margin-top:1.25rem}` +
	`form>div{width:100%}button{min-height:2.875rem;border:0;border-radius:.625rem;padding:0 1.125rem;` +
	`font:600 .9375rem system-ui,sans-serif;background:var(--ink);color:var(--bg);cursor:pointer}` +
	`.go{box-sizing:border-box;display:grid;place-items:center;min-height:2.875rem;max-width:23.75rem;border:1px solid var(--ink);border-radius:.625rem;` +
	`padding:.5rem 1.125rem;font:600 .9375rem system-ui,sans-serif;text-align:center;text-decoration:none;background:var(--ink);color:var(--bg)}` +
	`.go.no{border-color:var(--line);background:var(--sheet);color:var(--ink)}` +
	`.stop{margin:1.25rem 0 0;font-size:.875rem}.stop a{display:inline-block;color:var(--muted);padding:.75rem 0}` +
	`footer{display:flex;flex-wrap:wrap;gap:0 1.5rem;margin-top:3rem;font-size:.875rem}footer a{color:var(--muted);padding:.75rem 0}` +
	`.app{display:flex;flex-wrap:wrap;align-items:center;gap:.5rem .875rem;margin:0 0 1.5rem;padding:.625rem .875rem;` +
	`border:1px solid var(--line);border-radius:.6rem;background:var(--sheet);font-size:.9375rem}` +
	`.app .open{font-weight:600}.app .get{color:var(--muted);font-size:.875rem}`

// referrerPolicy is for every page here but one with NoReferrer.
const referrerPolicy = "same-origin"

// referrer is the policy of the page's meta tag and header.
func (v view) referrer() string {
	if v.NoReferrer {
		return "no-referrer"
	}
	return referrerPolicy
}

// Deps are what the pages need.
type Deps struct {
	Sharing  *sharing.Service
	Access   *access.Service
	Accounts *account.Service
	Signin   *access.Signin
	Legal    *legal.Service
	Log      *slog.Logger
	// LastChange is the number of the last change every reader can have heard
	// of; nil leaves out where a copy's page listens from.
	LastChange func() int64
	// FileOrigins are where a copy's files may be served from: this server
	// and object storage, as scheme://host, or scheme://*.host for a bucket
	// addressed by subdomain. File links redirect only there.
	FileOrigins []string
	AppURL      string
	Cookie      string
	// SigninCookie is the sign-in binding cookie for invite sign-up; the
	// API reads the same cookie when finishing the emailed link.
	SigninCookie  string
	SecureCookies bool
	// PublicURL is this server's address, for the report link on public
	// copies; empty leaves the report form's address for the visitor to fill.
	PublicURL string
	// Human checks the invite form; nil or a check with no site key is off.
	Human HumanCheck
	// ClientIP is the address a request came from, through the server's
	// trusted proxies; nil means the connection's address.
	ClientIP func(*http.Request) string
	// Clock is for the invite form's rate limit; nil means the system's.
	Clock kernel.Clock
	// GetApp is where phones get the app, linked beside Open in Cadenza.
	GetApp GetApp
}

// HumanCheck checks the proof a person sent a form. SiteKey is "" when off.
type HumanCheck interface {
	SiteKey() string
	Check(ctx context.Context, token, remoteIP, action string) error
}

const inviteAction = "invite"

// Pages serves the public pages.
type Pages struct {
	d   Deps
	csp string
	// humanCSP is csp with Cloudflare Turnstile's script and frame allowed,
	// for the one form that shows its widget.
	humanCSP string
	// copyCSP is the policy of a copy's page: the app's viewer script
	// (/viewer/viewer-page.js), its injected styles and the copy's files.
	copyCSP string
	mux     *http.ServeMux
	// invites is checked before any email or human check is attempted.
	invites *rateLimit
	// stops counts apart, so that who tried to sign up can still say no.
	stops *rateLimit
	views *rateLimit
	kept  *keptPages
}

// viewsPerMinute is how many /p/, /s/ and /l/ pages and files one address may
// open a minute: a page with a full gallery is about 30, a scraper far more.
const viewsPerMinute = 300

// New returns the pages' handler. Mount it at /p/, /s/, /l/, /invites/ and /invite/.
func New(d Deps) *Pages {
	sum := sha256.Sum256([]byte(style))
	base := "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'; img-src 'self' " +
		strings.Join(d.FileOrigins, " ") + "; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
	files := strings.Join(d.FileOrigins, " ")
	copyCSP := "default-src 'none'; script-src 'self' " + webapp.PageLinksHash + "; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: " + files +
		"; media-src 'self' blob: " + files + "; connect-src 'self' " + files + "; frame-src 'self' blob: data:; font-src 'self' data:; " +
		"form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
	p := &Pages{d: d, mux: http.NewServeMux(), csp: base, copyCSP: copyCSP, invites: newRateLimit(invitesPerMinute), stops: newRateLimit(invitesPerMinute), views: newRateLimit(viewsPerMinute), kept: newKeptPages(maxKept),
		humanCSP: base + "; script-src " + turnstileOrigin + "; frame-src " + turnstileOrigin + "; connect-src " + turnstileOrigin}
	p.mux.HandleFunc("GET /p/{slug}", p.public)
	p.mux.HandleFunc("GET /p/{slug}/files/{sha}", p.publicFile)
	p.mux.HandleFunc("GET /p/{slug}/remove", p.removeForm)
	p.mux.HandleFunc("POST /p/{slug}/remove", p.remove)
	p.mux.HandleFunc("GET /s/{slug}", p.person)
	p.mux.HandleFunc("GET /s/{slug}/files/{sha}", p.personFile)
	p.mux.HandleFunc("POST /s/{slug}/accept", p.accept)
	p.mux.HandleFunc("GET /l/{token}", p.shareLink)
	p.mux.HandleFunc("POST /l/accept", p.acceptShareLink)
	p.mux.HandleFunc("GET /notice/{token}", p.counterNotice)
	p.mux.HandleFunc("GET /invites/stop", p.stopForm)
	p.mux.HandleFunc("POST /invites/stop", p.stop)
	p.mux.HandleFunc("POST /invites/claim", p.claim)
	p.mux.HandleFunc("GET /invites/{token}", p.inviteForm)
	p.mux.HandleFunc("GET /invite/{token}", p.accountInviteForm)
	p.mux.HandleFunc("GET /invite/sent", p.accountInviteSent)
	p.mux.HandleFunc("POST /invite/accept", p.accountInviteAccept)
	return p
}

func (p *Pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if l := tracework.Log(r.Context(), p.d.Log); l != p.d.Log {
		w = pageWriter{w, l}
	}
	h := w.Header()
	h.Set("Content-Security-Policy", p.csp)
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Cache-Control", "no-store")
	// The forms here must post with their Origin: no-referrer makes browsers
	// send "Origin: null". same-origin still sends nothing to other sites.
	h.Set("Referrer-Policy", referrerPolicy)
	if slices.ContainsFunc([]string{"/p/", "/s/", "/l/", "/notice/"}, func(prefix string) bool { return strings.HasPrefix(r.URL.Path, prefix) }) {
		h.Set("Vary", "User-Agent") // phones get Open in Cadenza
		if wait := p.views.wait(p.clientIP(r), p.now()); wait > 0 {
			p.tooMany(w, wait, "Try again in %d s.")
			return
		}
	}
	p.mux.ServeHTTP(w, r)
}

// tooMany answers 429; message has one %d for the seconds.
func (p *Pages) tooMany(w http.ResponseWriter, wait time.Duration, message string) {
	secs := kernel.Seconds(wait)
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	p.render(w, http.StatusTooManyRequests, view{Title: "Too many attempts", Message: fmt.Sprintf(message, secs)})
}

// Rendering and redirect errors have only the response writer at hand.
type pageWriter struct {
	http.ResponseWriter
	log *slog.Logger
}

func (p *Pages) logger(w http.ResponseWriter) *slog.Logger {
	if pw, ok := w.(pageWriter); ok {
		return pw.log
	}
	return p.d.Log
}
