package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	sdk "go.opentelemetry.io/otel/sdk/trace"

	"github.com/mutex-solutions/cadenza/internal/adapters"
	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/observe"
	"github.com/mutex-solutions/cadenza/internal/adapters/webapp"
	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/mail/smtpmail"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Server is a running Cadenza.
type Server struct {
	closeTraces func() error
	requests    *observe.Requests
	cfg         Config
	log         *slog.Logger
	db          *infrastructure.Database
	store       infrastructure.Store
	bus         *eventlog.Bus
	notify      *notify.Service
	// signinSvc is signing in; its expired steps are cleaned while running.
	signinSvc *access.Signin
	accessSvc *access.Service
	accounts  *account.Service
	legal     *legal.Service
	api       *httpapi.API
	library   *library.Service // swept for deletion and retention
	// fileShare exports and opens .cadenza files, also from the console.
	fileShare *fileshare.Service
	// sharing keeps copies in sync with their originals while running, and is
	// swept for removed copies.
	sharing *sharing.Service
	// discovery advertises this server on the local network; nil when off.
	discovery *discovery.Announcer
	// writerLost receives an error if the database writer claim is lost
	// while serving; nil when the claim cannot be lost.
	writerLost <-chan error
	handler    http.Handler
	// banner, when set, gets the startup addresses and QR code (the
	// terminal of `cadenza-server serve`).
	banner io.Writer
	keys   keyJobs
	// setupToken is the first-run token, shown in the banner until setup.
	setupToken string
	// serve is listenAndServe, or what a test puts in its place.
	serve func(srv *http.Server, listening func()) error
	// reportMailEvery is how often the server looks whether the gathered
	// email about reports is due: a minute, unless a test sets it.
	reportMailEvery time.Duration
}

// Option changes how New builds the server. Production passes none.
type Option func(*options)

type options struct {
	exporter   sdk.SpanExporter
	wrapDriver sqlstore.DriverWrapper
	keys       *keyParts // a test's, in place of the real ones
}

// WithDriverWrapper wraps the database driver, so the benchmarks can count
// queries and time them (internal/bench).
func WithDriverWrapper(w sqlstore.DriverWrapper) Option {
	return func(o *options) { o.wrapDriver = w }
}

// New opens storage and builds every service (wire_gen.go). Close releases
// them.
func New(ctx context.Context, cfg Config, version string, log *slog.Logger, opts ...Option) (*Server, error) {
	log = observe.Log(log)
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if cfg.Addr == "" {
		if _, err := cfg.ResolveListen(); err != nil {
			return nil, err
		}
	}
	monitor, provider, err := o.monitor(cfg, log)
	if err != nil {
		return nil, err
	}
	if provider != nil {
		log = slog.New(traceLog{log.Handler()})
	}
	s, _, err := initialize(ctx, cfg, Version(version), log, o.wrapDriver)
	if err != nil {
		return nil, errors.Join(err, stopTraces(ctx, provider))
	}
	s.requests.Work = monitor
	keys := s.newKeyParts()
	if o.keys != nil {
		keys = *o.keys
	}
	s.connectKeys(keys)
	s.closeTraces = func() error { return stopTraces(ctx, provider) }
	if err := cfg.SaveListen(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

type parts struct {
	Config    Config
	Log       *slog.Logger
	DB        *infrastructure.Database
	Bus       *eventlog.Bus
	Blobs     infrastructure.Blobs
	Services  adapters.Services
	API       *httpapi.API
	MCP       adapters.MCP
	Version   Version
	Discovery *discovery.Announcer
	Mailer    account.Mailer
}

// assemble routes the API, MCP, links, health, metrics and the web app, and
// wraps them in the security, local-mode and logging layers.
func assemble(p parts) *Server {
	p.followStoredMode()
	cfg, log, svc, api, blobs := p.Config, p.Log, p.Services, p.API, p.Blobs
	s := &Server{cfg: cfg, log: log, serve: listenAndServe, db: p.DB, store: p.DB.Store, bus: p.Bus, notify: svc.Notify, signinSvc: svc.Signin, accessSvc: svc.Access,
		accounts: svc.Accounts, legal: svc.Legal, api: api, library: svc.Library, fileShare: svc.FileShare, sharing: svc.Sharing,
		discovery: p.Discovery, writerLost: p.DB.Lost}
	local := func() bool { return !svc.Accounts.Public() }
	if p.Discovery != nil {
		p.Discovery.FollowMode(svc.Accounts.Mode)
	}
	// An open sign-up's person accepted the terms when asking for the code.
	svc.Signin.OnSignUp(func(ctx context.Context, id kernel.OwnerID) error { return svc.Legal.RecordTerms(ctx, string(id)) })
	svc.Signin.OnAppSignupsFull(func() {
		log.Warn("the hour's sign-ups from the phone app are used; new addresses get no code until the hour is over", "per_hour", access.AppSignupsPerHour)
	})
	svc.Signin.OnAppSignupsAddressFull(func() { warnAppSignupsAddress(log) })
	svc.Accounts.OnDisable(usecase.OnDisable(svc.Signin, svc.Access, svc.Sharing))
	svc.Accounts.OnCopyRemoved(svc.Sharing.TellRemoved)
	svc.Accounts.OnHandleImported(svc.Sharing.KeepImported)
	svc.Signin.OnSSOJoin(svc.Sharing.KeepCompanyName)
	svc.Signin.OnEmailProved(svc.Sharing.OfferWaiting)
	svc.Accounts.OnReport(svc.Legal.AccountReported)
	mux := http.NewServeMux()
	mux.Handle("/api/v1/", cfg.requestBase(api, local))
	mux.Handle("/api/mcp", cfg.requestBase(p.MCP, local))
	// Apps and CLIs from before the move under /api hear that they must update.
	moved := httpapi.MovedAPI(s.log)
	mux.Handle("/v1/", moved)
	mux.Handle("/mcp", moved)
	mux.HandleFunc("GET "+access.SSOCallbackPath, api.SSOCallback)
	if blobs.Handler != nil {
		mux.Handle(diskblob.PathPrefix, blobs.Handler)
	}
	s.handleLinks(mux)
	s.handlePublicPages(mux, svc)
	hc := &health{s: s, storage: blobs.Check}
	mt := &metrics{s: s, token: cfg.MetricsToken, requests: observe.NewRequests(), streams: api.Streams, version: string(p.Version),
		usage: usageCache{read: svc.Accounts.Totals, log: log}}
	if m, ok := p.Mailer.(*smtpmail.Mailer); ok {
		hc.mail, hc.lastMail, mt.emails = m.Problem, m.Last, m.Counts
	}
	mux.Handle("GET /healthz", hc)
	mux.HandleFunc("GET /api/v1/server/qr.svg", s.serveQR)
	api.SetChecks(hc)
	mux.Handle("GET /metrics", mt)
	if cfg.Split() {
		mux.Handle("/", toWebApp(cfg.Hosted.WebURL))
		// The /p/ and /s/ pages draw with the viewer from this server.
		mux.Handle("GET /viewer/", webapp.Handler())
	} else {
		mux.Handle("/", webapp.Handler())
	}
	site := takedowns(s.legal, cfg.Hosted.WebURL, s.crossOrigin(mux))
	h := checkHost(cfg.Hosts(), localOnly(s.secure(site, func() bool { return !local() }), local))
	s.announceSetup(svc.Access, svc.Signin)
	s.requests = mt.requests
	s.handler = observe.Handler(h, log, mt.requests, "GET /healthz", "GET /metrics")
	return s
}

// secure adds security headers to every response. The policy follows the
// mode at each request: Turnstile is allowed only while the server is in
// Public mode, the only mode that uses it.
func (s *Server) secure(next http.Handler, public func() bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var policy string
		if !s.cfg.Trial() || !strings.HasPrefix(r.URL.Path, diskblob.PathPrefix) { // files on disk set their own
			var added []string
			if s.cfg.webSources(public()) {
				added = webapp.AddedServers(r)
			}
			policy = s.contentSecurityPolicy(public(), added) //nolint:contextcheck // naming the bucket on AWS calls nothing
		}
		webapp.SetSecurityHeaders(w.Header(), policy, s.cfg.Secure())
		if strings.EqualFold(r.Header.Get("Sec-Fetch-Dest"), "iframe") && (r.URL.Path != "/page-frame.html" || r.Method != http.MethodGet) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// contentSecurityPolicy lets the app load files from object storage, and
// Turnstile when it is configured and the server is public. With
// CADENZA_WEB_SOURCES it may also call every server Add a server can reach,
// and load files from those added in this browser. The policy itself is the
// web app's (webapp.ContentSecurityPolicy).
func (s *Server) contentSecurityPolicy(public bool, added []string) string {
	files := s.cfg.storageOrigins()
	var reach []string
	if s.cfg.webSources(public) {
		files, reach = append(files, added...), webapp.WebSourceOrigins
	}
	return webapp.ContentSecurityPolicy(files, reach, public && s.cfg.Accounts.TurnstileSiteKey != "")
}

// CatchUpSearch reads what search can't look inside yet, for a server that
// is not started with Run (the benchmark).
func (s *Server) CatchUpSearch(ctx context.Context) error {
	return s.store.SearchFill().CatchUp(ctx, s.log)
}

// KeepSearch keeps search up with what is written until ctx ends, for the
// same server.
func (s *Server) KeepSearch(ctx context.Context) { s.store.SearchFill().Run(ctx, s.log) }

// Handler is the server's HTTP handler (for tests).
func (s *Server) Handler() http.Handler { return s.handler }

// ShowBanner makes Run print where to open the server, with a QR code for
// phones, on w (the terminal that started it).
func (s *Server) ShowBanner(w io.Writer) { s.banner = w }

func (s *Server) stopStreams() {
	if s.api != nil {
		s.api.StopStreams()
	}
}

// ResetPassword sets the owner password from the command line. On a server
// with an owner address (CADENZA_OWNER_EMAIL) and no owner yet it refuses:
// making a password owner here would skip the emailed proof of the owner's
// address.
func (s *Server) ResetPassword(ctx context.Context, password string) error {
	svc := access.NewService(s.store.Access(), kernel.SystemClock{}, s.bus)
	if s.cfg.Accounts.OwnerEmail != "" {
		has, err := svc.HasOwner(ctx)
		if err != nil {
			return err
		}
		if !has {
			return kernel.Conflict("this server has no owner yet: its owner address makes it").
				WithFix("open the web app and sign in, or finish setup, with %s first", s.cfg.Accounts.OwnerEmail)
		}
	}
	return svc.ResetPassword(ctx, password)
}

// RemoveOwnerPasskeys removes the owner's lost passkeys and says how the
// owner signs in now.
func (s *Server) RemoveOwnerPasskeys(ctx context.Context) (access.OwnerPasskeysRemoved, error) {
	return s.signinSvc.RemoveOwnerPasskeys(ctx)
}

// Close gives up the claim on the database and releases storage.
func (s *Server) Close() error {
	return errors.Join(s.db.Close(), s.closeTraces())
}
