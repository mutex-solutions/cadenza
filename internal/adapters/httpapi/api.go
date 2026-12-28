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
	"strings"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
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

const (
	maxBody     = 1 << 20 // JSON bodies; file bytes never come here
	maxWait     = 30 * time.Second
	defaultWait = 25 * time.Second
)

// Deps are the services the API serves.
type Deps struct {
	// ServerName is how this server names itself to sources it connects to.
	ServerName string
	// Addresses reports reachable addresses and LAN discovery in Local mode;
	// used is the address the asking client reached the server at.
	Addresses     func(used string) ([]spec.ServerAddress, *spec.Discovery)
	Access        *access.Service
	Signin        *access.Signin
	Accounts      *account.Service
	Library       *library.Service
	Permission    *permission.Service
	Files         *files.Service
	Catalog       *catalog.Service
	Notify        *notify.Service
	FileShare     *fileshare.Service
	Links         *links.Service
	Sharing       *sharing.Service
	Events        eventlogdomain.Reader
	Bus           *eventlog.Bus
	Clock         kernel.Clock
	Log           *slog.Logger
	Version       string
	MinCLIVersion string
	MinAppVersion string
	// TrustedProxies are the proxies whose X-Forwarded-For is believed; none by default.
	TrustedProxies []netip.Prefix
	WebSources     bool
	HostedOff      bool
	// Human checks the web app's public forms; nil or a check with no site key is off.
	Human         HumanCheck
	SecureCookies bool
	Mode          string // spec.ModeLocal or spec.ModePublic
	Legal         *legal.Service
	LegalLinks    spec.Legal
	// WebOrigins are other origins (scheme://host[:port]) the web app is
	// served from; a browser change from one of them passes the origin check.
	WebOrigins []string
	ShareHosts []string
	PushApps   bool
	// StorageKind is "disk" or "S3", for admin-status.
	StorageKind string
	// AgentWritesPerMinute is how many writes one agent session may make a
	// minute: 0 means agentWritesPerMinute, below 0 no limit (benchmarks).
	AgentWritesPerMinute int
}

// Checks are the health checks admin-status shows; each returns nil while its part works.
type Checks interface {
	Storage(ctx context.Context) error
	Mail() error
}

// SetAddresses updates the address list after loading the startup mode, before serving.
func (a *API) SetAddresses(addresses func(string) ([]spec.ServerAddress, *spec.Discovery)) {
	a.d.Addresses = addresses
}

// SetChecks gives admin-status the server's health checks. Call it before serving.
func (a *API) SetChecks(c Checks) { a.checks = c }

// API is the HTTP handler for /v1.
type API struct {
	d      Deps
	checks Checks
	keys   bool // the calls about keys for agents are mounted
	// keyHelper checks a call signed by the helper of a request for a key.
	keyHelper func(r *http.Request, e spec.Endpoint) (*accessdomain.Principal, error)
	mux       *http.ServeMux
	limiter   *limiter
	streams   atomic.Int64  // open /api/v1/stream connections
	open      openCalls     // the calls each account holds open
	recheck   time.Duration // how often an open stream checks its sign-in again
	// shareRecheck is how long a held share request waits before it reads its
	// state again: a no reaches the agent once Undo is over.
	shareRecheck time.Duration
	// streamBase is cancelled by StopStreams so shutdown ends open streams
	// without cancelling ordinary in-flight requests.
	streamBase context.Context
	stopStream context.CancelFunc
}

type handler func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error

// New returns the HTTP API with every route from the spec registered.
func New(d Deps) *API {
	streamBase, stopStream := context.WithCancel(context.Background())
	a := &API{d: d, mux: http.NewServeMux(), limiter: newLimiter(d.Clock), recheck: heartbeat, shareRecheck: sharingdomain.UndoWindow,
		streamBase: streamBase, stopStream: stopStream}
	hs := a.accessHandlers()
	maps.Copy(hs, a.agentRoutes())
	maps.Copy(hs, a.questionRoutes())
	maps.Copy(hs, a.catalogRoutes())
	maps.Copy(hs, a.pairingRoutes())
	maps.Copy(hs, a.ownerRoutes())
	maps.Copy(hs, a.machineRoutes())
	maps.Copy(hs, a.notifyRoutes())
	maps.Copy(hs, a.libraryHandlers())
	a.addShared(hs)
	hs["trace"] = a.trace
	hs["artifact-people"] = a.artifactPeople
	hs["first-share"] = a.firstShare
	hs["share-give"] = a.give
	a.mentionHandlers(hs)
	hs["share-person-set"] = a.setSharePerson
	maps.Copy(hs, a.signinHandlers())
	maps.Copy(hs, a.signinAccountHandlers())
	maps.Copy(hs, a.accountHandlers())
	maps.Copy(hs, a.adminHandlers())
	maps.Copy(hs, a.updateCheckHandlers())
	maps.Copy(hs, a.inviteHandlers())
	maps.Copy(hs, a.deviceHandlers())
	maps.Copy(hs, a.artifactHandlers())
	maps.Copy(hs, a.archiveHandlers())
	maps.Copy(hs, a.fileShareHandlers())
	maps.Copy(hs, a.legalHandlers())
	maps.Copy(hs, a.linkHandlers())
	maps.Copy(hs, a.sharingHandlers())
	maps.Copy(hs, a.pageHandlers())
	maps.Copy(hs, a.copyLinkHandlers())
	maps.Copy(hs, a.shareLinkHandlers())
	maps.Copy(hs, a.agentLinkHandlers())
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
		writeErr(w, tracework.Log(r.Context(), a.d.Log), kernel.NotFound("no such API call: %s %s", r.Method, r.URL.Path))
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
		writeErr(w, tracework.Log(r.Context(), a.d.Log), err)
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

// wantsJSON reports whether r must bring the body of e as JSON.
func wantsJSON(r *http.Request, e spec.Endpoint) bool {
	return r.Method != http.MethodGet && e.Input != nil && (!e.OptionalInput || r.ContentLength != 0)
}

func (a *API) wrap(e spec.Endpoint, h handler) http.Handler {
	name := "usecase." + e.Name
	params := pathParams(e.Path)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if err := a.checkClient(r, e); err != nil {
			writeErr(w, tracework.Log(r.Context(), a.d.Log), err)
			return
		}
		if wantsJSON(r, e) && !isJSON(r) {
			writeErr(w, tracework.Log(r.Context(), a.d.Log), kernel.Invalid("send the body as JSON").WithFix("set Content-Type: application/json"))
			return
		}
		if err := a.publicLimit(e, r); err != nil {
			writeErr(w, tracework.Log(r.Context(), a.d.Log), err)
			return
		}
		// Redeeming or renewing an app's sign-in carries no cookie: PKCE and
		// the origin the code was handed to protect it (a web app with
		// several servers calls it from its own origin).
		if e.Name != "app-token" {
			if err := a.checkOrigin(r, e.Auth); err != nil {
				writeErr(w, tracework.Log(r.Context(), a.d.Log), err)
				return
			}
		}
		p, err := a.admit(r, e)
		if err == nil {
			err = a.agentLimit(r, p)
		}
		if err == nil {
			err = a.accountLimit(e, p)
		}
		if err != nil {
			writeErr(w, tracework.Log(r.Context(), a.d.Log), err)
			return
		}
		a.refreshCSRF(w, r)
		a.renewCookie(w, r, p)
		if err := checkParams(params, r); err != nil {
			writeErr(w, tracework.Log(r.Context(), a.d.Log), err)
			return
		}
		if tracework.Enabled(r.Context()) {
			ctx, finish := tracework.Start(r.Context(), name)
			defer finish()
			r = r.WithContext(ctx)
		}
		if err := h(w, r, p); err != nil {
			writeErr(w, tracework.Log(r.Context(), a.d.Log), err)
		}
	})
}

// publicLimit counts a POST without a sign-in against its client address's
// minute, before anything in it is read.
func (a *API) publicLimit(e spec.Endpoint, r *http.Request) error {
	if (e.Auth != spec.AuthNone && e.Auth != spec.AuthKeyHelper) || r.Method != http.MethodPost {
		return nil
	}
	return a.limiter.check(ipkey.Key(clientIP(r, a.d.TrustedProxies))+e.Name, attemptsPerMinute(e.Name))
}

// agentLimit counts an agent session's write against its minute: an agent
// stuck in a loop must not fill the library.
func (a *API) agentLimit(r *http.Request, p *accessdomain.Principal) error {
	if r.Method != http.MethodPost || p == nil || p.Role != accessdomain.RoleSession {
		return nil
	}
	return a.AllowAgentWrite(p.SessionID)
}

// AllowAgentWrite counts one write of an agent session, on this API or the
// MCP endpoint, or refuses it when the session made too many this minute.
func (a *API) AllowAgentWrite(sessionID string) error {
	limit := a.d.AgentWritesPerMinute
	switch {
	case limit < 0:
		return nil
	case limit == 0:
		limit = agentWritesPerMinute
	}
	return a.limiter.check("agent-writes#"+sessionID, limit)
}

// accountLimit counts a signed-in account's call to a costly endpoint
// against its minute.
func (a *API) accountLimit(e spec.Endpoint, p *accessdomain.Principal) error {
	limit, ok := accountPerMinute[e.Name]
	if !ok || p == nil {
		return nil
	}
	return a.limiter.check("account#"+string(p.Owner)+"#"+e.Name, limit)
}

// accountPerMinute limits endpoints that make work outside the account for
// each call: a test notification posts to an address the account chose, a
// report lands on the admins' list, finding people reads who is here,
// first-share reads every version, a new device writes rows, and starting a
// connection asks the address the account typed and keeps the answer for a
// while.
// app-code and passkey-add-start store a sign-in step for a while.
var accountPerMinute = map[string]int{
	"connection-start":       connectionsPerMinute,
	"device-register":        registersPerMinute,
	"first-share":            20,
	"notification-test":      5,
	"shared-report":          reportsPerMinute,
	"shared-artifact-report": reportsPerMinute,
	"people-find":            findsPerMinute,
	"app-code":               stepsPerMinute,
	"passkey-add-start":      stepsPerMinute,
}

// stepsPerMinute is far more than a person signing apps in needs.
const stepsPerMinute = 30

// registersPerMinute lets every device an account may have register again at
// once, as after an update.
const registersPerMinute = 30

// connectionsPerMinute is enough for somebody who mistypes an address a few times.
const connectionsPerMinute = 10

// findsPerMinute is enough for somebody typing a name.
const findsPerMinute = 60

// agentWritesPerMinute is far more than any agent at work needs.
const agentWritesPerMinute = 600

// attemptsPerMinute limits calls that need no login, per client address.
// Polling a pairing needs its random secret, so guessing is no concern; the
// limit only has to allow `cadenza login` polling every 2 s, with several
// machines behind one address.
func attemptsPerMinute(endpoint string) int {
	switch endpoint {
	case "pair-poll", "trusted-device-poll", "connection-poll":
		return 120
	case "trusted-device-cancel": // one for every request the address made, and a retry
		return 30
	case "app-token": // phones behind one address renew every 15 minutes
		return 60
	case "report", "report-counter":
		return reportsPerMinute
	case "key-check": // a helper asks every second while a key is in use: 50 at once behind one address
		return 3000
	case "key-end": // sent again after 1, 2 and 4 seconds, then every 30
		return 600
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
	return decodeBody(r, v, false)
}

// decodeOptional is decode for a call with OptionalInput.
func decodeOptional(r *http.Request, v any) error {
	if r.ContentLength == 0 {
		return nil
	}
	return decode(r, v)
}

func decodeBody(r *http.Request, v any, strict bool) error {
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
	dec := json.NewDecoder(bytes.NewReader(raw))
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return kernel.Invalid("the request body is empty")
		}
		return kernel.Invalid("the request body is not valid JSON: %v", err)
	}
	return nil
}

func errNUL() error {
	return kernel.Invalid("the request contains a NUL character").WithFix("remove the NUL characters (\\u0000) from the text")
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	return sendJSON(w, status, v, false)
}

func sendJSON(w http.ResponseWriter, status int, v any, compress bool) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if v == nil {
		w.WriteHeader(status)
		_, err := w.Write([]byte("{}\n"))
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	// Stored JSON can still carry escapes from an earlier encoding.
	body := kernel.PlainJSON(buf.Bytes())
	if compress && len(body) >= 2048 {
		return writeCompressed(w, body)
	}
	w.WriteHeader(status)
	_, err := w.Write(body)
	return err
}

func ok(w http.ResponseWriter, v any) error { return writeJSON(w, http.StatusOK, v) }

func actor(p *accessdomain.Principal) library.Actor {
	return library.Actor{Owner: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, MachineName: p.MachineName, Agent: p.Agent}
}
