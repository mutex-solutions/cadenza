package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/links"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Limits.
const (
	maxBody     = 1 << 20 // JSON bodies; file bytes never come here
	maxWait     = 30 * time.Second
	defaultWait = 25 * time.Second
)

// Deps are the services the API serves.
type Deps struct {
	// ServerName is how this server names itself to sources it connects to.
	ServerName string
	// Addresses lists where clients reach this server (Local mode); nil when unknown.
	Addresses func() []spec.ServerAddress
	Access    *access.Service
	// Signin is signing in: passkeys, email links, SSO, devices, the log.
	Signin *access.Signin
	// Accounts is the mode, accounts, invites, quotas and reports (ADR-0011).
	Accounts *account.Service
	Library  *library.Service
	// Permission is who can read what: the owner's side of it.
	Permission *permission.Service
	Files      *files.Service
	Catalog    *catalog.Service
	Notify     *notify.Service
	// FileShare exports and opens .cadenza files.
	FileShare *fileshare.Service
	// Links answers what a pasted link points at.
	Links *links.Service
	// Sharing is share hosts, copies, people and consent.
	Sharing *sharing.Service
	Events  eventlogdomain.Reader
	Bus     *eventlog.Bus
	Clock   kernel.Clock
	Log     *slog.Logger
	Version string
	// MinCLIVersion is the oldest CLI this server accepts; older CLIs are told to upgrade.
	MinCLIVersion string
	// MinAppVersion is the oldest phone app this server serves; the app
	// compares it with its own version and asks to be updated.
	MinAppVersion string
	// TrustedProxies are the proxies in front of the server whose
	// X-Forwarded-For is believed (CADENZA_TRUSTED_PROXIES); none by default.
	TrustedProxies []netip.Prefix
	// WebSources lets this server's own web app add other servers as sources
	// (Version.WebSources).
	WebSources bool
	// HostedOff hides Cadenza Hosted from this server's apps (Version.HostedOff).
	HostedOff bool
	// Human checks the web app's public forms (Cloudflare Turnstile); nil
	// or a check with no site key is off.
	Human HumanCheck
	// SecureCookies sets the Secure flag (true when served over HTTPS).
	SecureCookies bool
	// Mode is the server mode (spec.ModeLocal or spec.ModePublic), told to the apps.
	Mode string
	// Legal runs reports, takedowns and the terms people accept.
	Legal *legal.Service
	// LegalLinks are the terms, privacy, support and status addresses /api/v1/version shows.
	LegalLinks spec.Legal
	// WebOrigins are other origins (scheme://host[:port]) the web app is
	// served from; a browser change from one of them passes the origin check.
	WebOrigins []string
	// ShareHosts are the hosts this server's links use (Version.ShareHosts).
	ShareHosts []string
	// PushApps is set when the server can notify the phone apps.
	PushApps bool
	// StorageKind names where files are kept, for admin-status: disk or S3.
	StorageKind string
	// AgentWritesPerMinute is how many writes one agent session may make a
	// minute: 0 means agentWritesPerMinute, below 0 no limit (benchmarks).
	AgentWritesPerMinute int
}

// Checks are the server's health checks admin-status shows: each returns
// nil while its part works.
type Checks interface {
	Storage(ctx context.Context) error
	// Mail is the setting that stops every email, when email is set up.
	Mail() error
}

// SetChecks gives admin-status the server's health checks. Call it before
// serving.
func (a *API) SetChecks(c Checks) { a.checks = c }

// API is the HTTP handler for /v1.
type API struct {
	d       Deps
	checks  Checks
	mux     *http.ServeMux
	limiter *limiter
	streams atomic.Int64  // open /api/v1/stream connections
	recheck time.Duration // how often an open stream checks its sign-in again
	// streamBase is cancelled by StopStreams so shutdown ends open streams
	// without cancelling ordinary in-flight requests.
	streamBase context.Context
	stopStream context.CancelFunc
}

// handler is one endpoint's implementation.
type handler func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error

// New returns the HTTP API with every route from the spec registered.
func New(d Deps) *API {
	streamBase, stopStream := context.WithCancel(context.Background())
	a := &API{d: d, mux: http.NewServeMux(), limiter: newLimiter(d.Clock), recheck: heartbeat,
		streamBase: streamBase, stopStream: stopStream}
	hs := a.accessHandlers()
	maps.Copy(hs, a.agentRoutes())
	maps.Copy(hs, a.catalogRoutes())
	maps.Copy(hs, a.pairingRoutes())
	maps.Copy(hs, a.ownerRoutes())
	maps.Copy(hs, a.machineRoutes())
	maps.Copy(hs, a.notifyRoutes())
	maps.Copy(hs, a.libraryHandlers())
	maps.Copy(hs, a.signinHandlers())
	maps.Copy(hs, a.signinAccountHandlers())
	maps.Copy(hs, a.accountHandlers())
	maps.Copy(hs, a.adminHandlers())
	maps.Copy(hs, a.inviteHandlers())
	maps.Copy(hs, a.deviceHandlers())
	maps.Copy(hs, a.artifactHandlers())
	maps.Copy(hs, a.fileShareHandlers())
	maps.Copy(hs, a.legalHandlers())
	maps.Copy(hs, a.linkHandlers())
	maps.Copy(hs, a.sharingHandlers())
	maps.Copy(hs, a.connectionHandlers())
	maps.Copy(hs, a.syncHandlers())
	maps.Copy(hs, a.hostKeyHandlers())
	maps.Copy(hs, a.peopleHandlers())
	for _, e := range spec.Endpoints {
		h, ok := hs[e.Name]
		if !ok {
			panic("httpapi: no handler for endpoint " + e.Name)
		}
		a.mux.Handle(e.Method+" "+e.Path, a.wrap(e, h))
	}
	a.mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, a.d.Log, kernel.NotFound("no such API call: %s %s", r.Method, r.URL.Path))
	})
	// Under /api/v1/admin/ a caller who isn't an admin gets the admin calls' one
	// answer, 403, for any path, so the area answers alike whatever is asked.
	a.mux.HandleFunc("/api/v1/admin/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		p, err := a.authenticate(r, spec.AuthOwner)
		if err == nil {
			err = checkPersonGuard(spec.GuardAdmin, p)
		}
		if err == nil {
			err = kernel.NotFound("no such API call: %s %s", r.Method, r.URL.Path)
		}
		writeErr(w, a.d.Log, err)
	})
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.setVersionHeaders(w)
	a.mux.ServeHTTP(w, r)
}

// Streams is the number of open live streams (for metrics).
func (a *API) Streams() int64 { return a.streams.Load() }

// StopStreams ends every open event stream; graceful shutdown calls it so
// streams do not hold the server's shutdown deadline.
func (a *API) StopStreams() { a.stopStream() }

// StreamContext returns a context for a streaming handler: it ends when the
// request ends or StopStreams is called. Callers defer the returned stop.
func (a *API) StreamContext(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(a.streamBase, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

// wrap applies authentication, rate limits and error handling.
func (a *API) wrap(e spec.Endpoint, h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if err := a.checkClient(r, e); err != nil {
			writeErr(w, a.d.Log, err)
			return
		}
		if r.Method != http.MethodGet && e.Input != nil && !isJSON(r) {
			writeErr(w, a.d.Log, kernel.Invalid("send the body as JSON").WithFix("set Content-Type: application/json"))
			return
		}
		if err := a.publicLimit(e, r); err != nil {
			writeErr(w, a.d.Log, err)
			return
		}
		// Redeeming or renewing an app's sign-in carries no cookie: PKCE and
		// the origin the code was handed to protect it (a web app with
		// several servers calls it from its own origin).
		if e.Name != "app-token" {
			if err := a.checkOrigin(r, e.Auth); err != nil {
				writeErr(w, a.d.Log, err)
				return
			}
		}
		p, err := a.authenticate(r, e.Auth)
		if err == nil {
			err = checkPersonGuard(e.Guard, p)
		}
		if err == nil {
			err = a.agentLimit(e, r, p)
		}
		if err != nil {
			writeErr(w, a.d.Log, err)
			return
		}
		a.refreshCSRF(w, r)
		a.renewCookie(w, r, p)
		if err := checkParams(e, r); err != nil {
			writeErr(w, a.d.Log, err)
			return
		}
		if err := h(w, r, p); err != nil {
			writeErr(w, a.d.Log, err)
		}
	})
}

// attemptsPerMinute limits calls that need no login, per client address.
// Polling a pairing needs the pairing's random secret, so guessing is not a
// concern; it only has to allow `cadenza login` checking every 2 s while the
// owner approves, with room for several machines behind one address.
// publicLimit counts a call that needs no credentials against its address's
// minute, for every change (sign-in, pairing, reports).
func (a *API) publicLimit(e spec.Endpoint, r *http.Request) error {
	if e.Auth != spec.AuthNone || r.Method != http.MethodPost {
		return nil
	}
	return a.limiter.check(ipkey.Key(clientIP(r, a.d.TrustedProxies))+e.Name, attemptsPerMinute(e.Name))
}

// agentLimit counts an agent session's write against its minute: an agent
// stuck in a loop must not fill the library.
func (a *API) agentLimit(e spec.Endpoint, r *http.Request, p *accessdomain.Principal) error {
	if !e.Agent || r.Method != http.MethodPost || p.Role != accessdomain.RoleSession {
		return nil
	}
	limit := a.d.AgentWritesPerMinute
	switch {
	case limit < 0:
		return nil
	case limit == 0:
		limit = agentWritesPerMinute
	}
	return a.limiter.check("agent-writes#"+p.SessionID, limit)
}

// agentWritesPerMinute is how many posts, questions and other writes one
// agent session may make a minute: far more than any agent at work needs.
const agentWritesPerMinute = 600

func attemptsPerMinute(endpoint string) int {
	switch endpoint {
	case "pair-poll", "trusted-device-poll", "connection-poll":
		return 120
	case "app-token": // phones behind one address renew every 15 minutes
		return 60
	case "report", "report-counter":
		return reportsPerMinute
	}
	return 10
}

func isJSON(r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	return strings.HasPrefix(ct, "application/json")
}

func (a *API) authenticate(r *http.Request, need spec.Auth) (*accessdomain.Principal, error) {
	if need == spec.AuthNone {
		return nil, nil
	}
	token := bearer(r)
	if token == "" {
		token = a.cookieValue(r, CookieName)
		if err := a.checkCSRF(r, token); err != nil {
			return nil, err
		}
	}
	if token == "" {
		return nil, kernel.Unauthorized("no credentials").WithFix("sign in, or pass a Cadenza key as a Bearer token")
	}
	if need == spec.AuthHostKey {
		return a.hostKey(r, token)
	}
	p, err := a.d.Access.Authenticate(r.Context(), token)
	if err != nil {
		return nil, err
	}
	ok := false
	switch need {
	case spec.AuthOwner:
		ok = p.Person()
	case spec.AuthMachine:
		ok = p.Role == accessdomain.RoleMachine
	case spec.AuthSession:
		ok = p.Role == accessdomain.RoleSession
	case spec.AuthAny:
		ok = p.Person() || p.Role == accessdomain.RoleSession
	}
	if !ok {
		return nil, kernel.Forbidden("a %s credential cannot make this call", p.Role)
	}
	return p, nil
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if t, ok := strings.CutPrefix(h, "Bearer "); ok {
		return strings.TrimSpace(t)
	}
	return ""
}

// decode reads a JSON body into v. Text with a NUL character is refused:
// no store can hold it.
func decode(r *http.Request, v any) error {
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxBody))
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return kernel.Invalid("the request body is larger than 1 MB").WithFix("send files by upload, not inside JSON")
	}
	if err != nil {
		return kernel.Invalid("the request body could not be read: %v", err)
	}
	if kernel.JSONHasNUL(raw) {
		return errNUL()
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return kernel.Invalid("the request body is empty")
		}
		return kernel.Invalid("the request body is not valid JSON: %v", err)
	}
	return nil
}

// errNUL refuses text with a NUL character in it.
func errNUL() error {
	return kernel.Invalid("the request contains a NUL character").WithFix("remove the NUL characters (\\u0000) from the text")
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		_, err := w.Write([]byte("{}\n"))
		return err
	}
	return json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, v any) error { return writeJSON(w, http.StatusOK, v) }

// StatusOf maps an error kind to an HTTP status.
func StatusOf(k kernel.Kind) int {
	switch k {
	case kernel.KindInvalid:
		return http.StatusBadRequest
	case kernel.KindNotFound:
		return http.StatusNotFound
	case kernel.KindConflict:
		return http.StatusConflict
	case kernel.KindUnauthorized:
		return http.StatusUnauthorized
	case kernel.KindForbidden:
		return http.StatusForbidden
	case kernel.KindRateLimited:
		return http.StatusTooManyRequests
	case kernel.KindUnavailable:
		return http.StatusServiceUnavailable
	case kernel.KindOutdated:
		return http.StatusUpgradeRequired
	default:
		return http.StatusInternalServerError
	}
}

func writeErr(w http.ResponseWriter, log *slog.Logger, err error) {
	var ke *kernel.Error
	if !errors.As(err, &ke) {
		ke = kernel.Internal(err, "unexpected error")
	}
	// The request id was set on the response before the handler ran
	// (internal/adapters/observe); it lets someone match the error to the logs.
	id := w.Header().Get(spec.HeaderRequestID)
	body := spec.Error{Error: spec.ErrorBody{Kind: string(ke.Kind), Message: ke.Msg, Fix: ke.Fix, RequestID: id, ArtifactID: ke.ArtifactID}}
	if ke.RetryAfter > 0 {
		body.Error.RetryAfter = kernel.Seconds(ke.RetryAfter)
		w.Header().Set("Retry-After", strconv.Itoa(body.Error.RetryAfter))
	}
	if ke.Kind == kernel.KindInternal {
		log.Error("internal error", "error", err, "request_id", id)
		body.Error.Message = "something went wrong on the server"
	}
	if errors.Is(err, context.Canceled) {
		return // the client went away
	}
	if err := writeJSON(w, StatusOf(ke.Kind), body); err != nil {
		log.Debug("writing error response", "error", err)
	}
}

// actor turns a session principal into a library actor.
func actor(p *accessdomain.Principal) library.Actor {
	return library.Actor{Owner: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, MachineName: p.MachineName, Agent: p.Agent}
}
