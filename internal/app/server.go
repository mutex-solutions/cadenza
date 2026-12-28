package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	sdk "go.opentelemetry.io/otel/sdk/trace"

	"github.com/mutex-solutions/cadenza/internal/adapters"
	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/observe"
	"github.com/mutex-solutions/cadenza/internal/adapters/webapp"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/mail/smtpmail"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/turnstile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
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
	s := &Server{cfg: cfg, log: log, serve: listenAndServe, db: p.DB, store: p.DB.Store, bus: p.Bus, notify: svc.Notify, signinSvc: svc.Signin,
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
		hc.mail, mt.emails = m.Problem, m.Counts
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
			if s.cfg.WebSources {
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
	if s.cfg.WebSources {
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

// warnAboutSettings logs settings that start but leave the server open or
// its web app unusable.
func (s *Server) warnAboutSettings() {
	if s.cfg.plainHTTP() {
		s.log.Warn("passwords and sign-ins reach this server unencrypted; put HTTPS in front and set CADENZA_PUBLIC_URL to the https address",
			"public_url", s.cfg.PublicURL)
	}
	if s.cfg.webAppUnrelated() {
		s.log.Warn("nobody can sign in to the web app: it is on another domain than the server, and browsers don't send the sign-in there; "+
			"put both under one parent domain, such as cadenza.example.com and cadenza-api.example.com, or leave CADENZA_WEB_URL unset",
			"web_url", s.cfg.Hosted.WebURL, "public_url", s.cfg.PublicURL)
	}
	if turnstile.TestSecret(s.cfg.Accounts.TurnstileSecret) {
		s.log.Warn("Turnstile uses Cloudflare's test keys: the human check proves nothing; use real keys in production")
	}
}

// Run serves until ctx ends, then shuts down gracefully and waits for every
// background worker before returning, so Close never races a worker. If the
// database writer claim is lost, it stops serving at once and returns the
// error.
func (s *Server) Run(ctx context.Context) error {
	if err := s.prepareUpdateCheck(ctx); err != nil {
		return fmt.Errorf("the update check is off, but the database can't store that its schedule ended: %w", err)
	}
	if err := s.reconcileKeys(ctx); err != nil {
		return err
	}
	s.removeLeftKeys(ctx)
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	requests := &requestDrain{handler: s.handler}
	requestCtx, cancelRequests := context.WithCancel(context.WithoutCancel(ctx))
	srv := &http.Server{Addr: s.cfg.Addr, Handler: requests, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: time.Minute, IdleTimeout: 2 * time.Minute, BaseContext: func(net.Listener) context.Context { return requestCtx }}
	// Only open event streams are ended for shutdown; ordinary requests keep
	// draining in the shutdown window.
	srv.RegisterOnShutdown(s.stopStreams)
	var workers sync.WaitGroup
	start := func(job func(context.Context)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			job(s.requests.Work.Background(runCtx))
		}()
	}
	start(func(ctx context.Context) { s.notify.Run(ctx, s.bus, s.store.Settings()) })
	start(s.pruneEvents)
	start(func(ctx context.Context) { s.cleanSteps(ctx, s.signinSvc) })
	start(s.sendMail)
	start(s.mailReports)
	start(s.sweep)
	start(s.sharing.RunMentions)
	start(func(ctx context.Context) { s.sharing.RunSync(ctx) })
	listening := make(chan struct{})
	start(func(ctx context.Context) { s.checkForUpdates(ctx, listening) })
	start(s.keepCanvases)
	for _, loop := range s.keyLoops() {
		start(loop)
	}
	if s.discovery != nil {
		start(s.discovery.Run)
	}
	errc := make(chan error, 1)
	workers.Go(func() { errc <- s.serve(srv, func() { close(listening) }) })
	s.log.Info("cadenza server listening", s.listening()...)
	start(func(ctx context.Context) { s.store.SearchFill().Run(ctx, s.log) })
	s.saveSetupToken()
	if s.banner != nil {
		PrintAddresses(s.banner, s.cfg, s.setupToken, true)
	}
	s.warnAboutSettings()
	defer func() {
		cancelRequests()
		requests.wait()
		workers.Wait()
		s.sharing.FinishMail()
		s.finishReportMail(ctx)
	}()
	var failure error
	select {
	case failure = <-errc:
	case failure = <-s.writerLost:
		s.log.Error("lost the database writer lock; stopping so that only one server writes", "error", failure.Error(),
			"next", "a restart waits up to CADENZA_DATABASE_LOCK_WAIT for the lock (docs/maintainers/hosted-runbook.md)")
	case <-ctx.Done():
		stop()
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return drainHTTP(shutdown, srv)
	}
	stop()
	s.stopStreams()
	return errors.Join(failure, srv.Close())
}

// sendMail sends the waiting sign-in emails and logs what the mail server refuses.
func (s *Server) sendMail(ctx context.Context) {
	s.signinSvc.RunMail(ctx, func(err error) {
		// The mail server's own words can repeat the address: log the step and code only.
		if errors.Is(err, smtpmail.ErrNoTLS) {
			s.log.Error("no email can be sent: the mail server offers no TLS and isn't on this computer; "+
				"the apps and /healthz now say email is failing", "fix", smtpmail.ErrNoTLS.Fix)
			return
		}
		reason, code := smtpmail.Summary(err)
		s.log.Warn("sending a sign-in email failed", "reason", reason, "smtp_code", code)
	})
}

// prepareUpdateCheck stores that the update check is off, if it is, also when
// the server is told to stop meanwhile.
func (s *Server) prepareUpdateCheck(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return s.accounts.PrepareUpdateCheck(ctx)
}

// checkForUpdates runs the daily update check once the server listens: nobody
// can switch it off on a server that can't be reached.
func (s *Server) checkForUpdates(ctx context.Context, listening <-chan struct{}) {
	select {
	case <-ctx.Done():
	case <-listening:
		s.accounts.RunUpdateCheck(ctx, s.log)
	}
}

// listenAndServe calls listening once the address is taken.
func listenAndServe(srv *http.Server, listening func()) error {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", cmp.Or(srv.Addr, ":http"))
	if err != nil {
		return err
	}
	listening()
	return srv.Serve(ln)
}

// pruneEvents deletes events older than the retention window once a day.
func (s *Server) pruneEvents(ctx context.Context) {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		if n, err := s.store.Events().DeleteEventsBefore(ctx, time.Now().Add(-eventlogdomain.Retention)); err != nil {
			s.log.Warn("pruning events failed", "error", err)
		} else if n > 0 {
			s.log.Info("pruned old events", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// keepCanvases keeps what was written in canvases that rest as versions.
func (s *Server) keepCanvases(ctx context.Context) {
	s.library.RunKeep(ctx, func(err error) { s.log.Warn("keeping canvas versions failed", "error", err) })
}

// sweep deletes archived artifacts past retention and removes deleted
// artifacts and the content of removed copies for good after their grace
// period, and upload grants nobody can use any more, every hour.
func (s *Server) sweep(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if res, err := s.library.Sweep(ctx); err != nil {
			s.log.Warn("deletion sweep failed", "error", err)
		} else if res.Expired > 0 || res.Purged > 0 {
			s.log.Info("deletion sweep", "archived_deleted", res.Expired, "purged", res.Purged)
		}
		if n, err := s.sharing.Sweep(ctx); err != nil {
			s.log.Warn("deleting the content of removed copies failed", "error", err)
		} else if n > 0 {
			s.log.Info("deleted the content of removed copies", "copies", n)
		}
		if n, err := s.store.Files().DropUploadGrants(ctx, time.Now().Add(-files.UploadGrantTTL)); err != nil {
			s.log.Warn("deleting expired upload grants failed", "error", err)
		} else if n > 0 {
			s.log.Info("deleted expired upload grants", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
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

// listening is what the start-up log line says. The address a container
// made up for itself (localhost at its own port) is left out: nobody opens it.
func (s *Server) listening() []any {
	attrs := []any{"addr", s.cfg.Addr}
	if !s.cfg.autoURL || s.cfg.ownInterfaces() {
		attrs = append(attrs, "public_url", s.cfg.PublicURL)
	}
	return append(attrs, "mode", s.accounts.Mode())
}

// warnAppSignupsAddress says that people at one address get no sign-up code
// from the phone app for now, and what makes a whole server look like one
// address.
func warnAppSignupsAddress(log *slog.Logger) {
	log.Warn("one address used its hour's sign-ups from the phone app; more from it get no code until the hour is over. "+
		"If a reverse proxy sits in front of this server, name it in CADENZA_TRUSTED_PROXIES, or everybody shares its address",
		"per_address", access.AppSignupsPerAddress)
}
