package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/adapters/observe"
	"github.com/mutex-solutions/cadenza/internal/adapters/webapp"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/mail/smtpmail"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/markdown"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/expopush"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/fcm"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/webpush"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
)

// store is what both database engines provide.
type store interface {
	Access() access.Store
	Account() account.Store
	Archive() account.Archive
	Library() library.Store
	Permission() permission.Store
	Files() files.Repo
	Catalog() catalog.Repo
	Notify() notify.Repo
	Events() eventlog.Reader
	Settings() sqlstore.Settings
	Legal() legal.Repo
	Ping(ctx context.Context) error
	// PoolStats are the connection pools' counters, by pool name (metrics).
	PoolStats() map[string]sql.DBStats
	// ClaimWriter makes this process the database's only writer (the live
	// event bus orders events in one process), until release.
	ClaimWriter(ctx context.Context) (release func() error, err error)
	Close() error
}

// Server is a running Cadenza.
type Server struct {
	cfg     Config
	log     *slog.Logger
	store   store
	release func() error // gives up the claim on the database
	bus     *eventlog.Bus
	notify  *notify.Service
	// signinSvc is signing in; its expired steps are cleaned while running.
	signinSvc *access.Signin
	// mailer is the one SMTP mailer (invites and sign-in links); nil without email.
	mailer  account.Mailer
	legal   *legal.Service
	library *library.Service // swept for deletion and retention
	// fileShare exports and opens .cadenza files, also from the console.
	fileShare *fileshare.Service
	handler   http.Handler
}

// Option changes how New builds the server. Production passes none.
type Option func(*options)

type options struct {
	wrapDriver sqlstore.DriverWrapper
}

// WithDriverWrapper wraps the database driver, so the benchmarks can count
// queries and time them (internal/bench).
func WithDriverWrapper(w sqlstore.DriverWrapper) Option {
	return func(o *options) { o.wrapDriver = w }
}

// New opens storage and builds every service. Close releases them.
func New(ctx context.Context, cfg Config, version string, log *slog.Logger, opts ...Option) (*Server, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	st, err := openStore(ctx, cfg, o.wrapDriver, log)
	if err != nil {
		return nil, err
	}
	release, err := st.ClaimWriter(ctx)
	if err != nil {
		st.Close()
		return nil, err
	}
	s := &Server{cfg: cfg, log: log, store: st, release: release}
	// This process is the only writer and nothing is being written yet, so
	// the log's highest number is settled.
	latest, err := st.Events().MaxSeq(ctx)
	if err == nil {
		s.bus = eventlog.NewBus(latest, eventlog.WithLog(log))
		err = s.build(ctx, version)
	}
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func openStore(ctx context.Context, cfg Config, wrap sqlstore.DriverWrapper, log *slog.Logger) (store, error) {
	if path, ok := strings.CutPrefix(cfg.Database, "sqlite:"); ok {
		if path != ":memory:" {
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return nil, fmt.Errorf("create database folder: %w", err)
			}
		}
		return sqlite.OpenWrapped(ctx, path, wrap, log)
	}
	return postgres.OpenWrapped(ctx, cfg.Database, wrap)
}

func (s *Server) build(ctx context.Context, version string) error {
	clock := kernel.SystemClock{}
	blobs, storage, blobHandler, err := s.blobStore(ctx)
	if err != nil {
		return err
	}
	senders, vapidPublic, err := s.senders(ctx)
	if err != nil {
		return err
	}
	md := markdown.New()
	accountSvc, err := s.accounts(ctx, blobs, clock)
	if err != nil {
		return err
	}
	accessSvc := access.NewService(s.store.Access(), clock, s.bus)
	accessSvc.UseGate(accountSvc)
	if s.cfg.Local() {
		key := access.NewConsoleKey()
		if err := writeConsoleKey(s.cfg.DataDir, key); err != nil {
			return err
		}
		accessSvc.EnableLocalMode(key)
	}
	filesSvc := files.NewService(s.store.Files(), blobs, clock)
	filesSvc.UseQuota(accountSvc)
	catalogSvc := catalog.NewService(s.store.Catalog(), md, clock)
	permSvc := permission.NewService(permission.Deps{Store: s.store.Permission(), Artifacts: library.Artifacts{Store: s.store.Library()},
		Clock: clock, Publisher: s.bus})
	librarySvc := library.NewService(library.Deps{Store: s.store.Library(), Files: filesSvc, Templates: catalogSvc, Renderer: md,
		Clock: clock, Publisher: s.bus, Permissions: permSvc, Sessions: accessSvc, Quota: accountSvc, BaseURL: s.cfg.Hosted.WebURL})
	s.library = librarySvc
	s.notify = notify.NewService(s.store.Notify(), senders, librarySvc, clock, s.log, vapidPublic)
	if s.legal, err = legal.NewService(ctx, legal.Deps{Store: s.store.Legal(), Clock: clock, Log: s.log, Hosts: s.cfg.Hosts(),
		TermsVersion: s.cfg.Hosted.Legal.TermsVersion}); err != nil {
		return err
	}
	if s.fileShare, err = s.newFileShare(ctx, librarySvc, filesSvc, blobs, clock); err != nil {
		return err
	}

	if s.signinSvc, err = s.signin(clock, accountSvc); err != nil {
		return err
	}
	api := httpapi.New(httpapi.Deps{Access: accessSvc, Signin: s.signinSvc, Accounts: accountSvc, Library: librarySvc, Permission: permSvc, Files: filesSvc, Catalog: catalogSvc,
		Notify: s.notify, FileShare: s.fileShare, Links: links.NewService([]string{s.cfg.publicHost()}, librarySvc, links.NoCopies{}), Events: s.store.Events(), Bus: s.bus, Clock: clock, Log: s.log, Version: version,
		MinCLIVersion: s.cfg.MinCLIVersion, MinAppVersion: s.cfg.MinAppVersion, SecureCookies: s.cfg.Secure(),
		Mode: s.cfg.mode(), Legal: s.legal, LegalLinks: s.cfg.Hosted.Legal})
	mcp := mcphttp.New(mcphttp.Deps{Access: accessSvc, Library: librarySvc, Files: filesSvc, Catalog: catalogSvc, Version: version})

	mux := http.NewServeMux()
	mux.Handle("/v1/", api)
	mux.Handle("/mcp", mcp)
	mux.HandleFunc("GET "+access.SSOCallbackPath, api.SSOCallback)
	if blobHandler != nil {
		mux.Handle(diskblob.PathPrefix, blobHandler)
	}
	s.handleLinks(mux)
	mux.Handle("GET /healthz", &health{s: s, storage: storage})
	requests := observe.NewRequests()
	mux.Handle("GET /metrics", &metrics{s: s, token: s.cfg.MetricsToken, requests: requests, streams: api.Streams, version: version})
	if s.cfg.Split() {
		mux.Handle("/", toWebApp(s.cfg.Hosted.WebURL))
	} else {
		mux.Handle("/", webapp.Handler())
	}
	site := takedowns(s.legal, s.cfg.Hosted.WebURL, s.crossOrigin(mux))
	h := localOnly(s.secure(site), func() bool { return s.cfg.Local() || !accountSvc.Public() })
	s.handler = observe.Handler(h, s.log, requests, "GET /healthz", "GET /metrics")
	return nil
}

// blobStore returns S3, or local disk in trial mode (with its HTTP handler),
// and the check /healthz runs on it.
// accounts builds the account context: the mode, email and limits.
func (s *Server) accounts(ctx context.Context, blobs files.BlobStore, clock kernel.Clock) (*account.Service, error) {
	var mailer account.Mailer
	if s.cfg.Accounts.SMTPURL != "" {
		m, err := smtpmail.New(smtpmail.Config{URL: s.cfg.Accounts.SMTPURL, From: s.cfg.Accounts.SMTPFrom})
		if err != nil {
			return nil, fmt.Errorf("email: %w", err)
		}
		mailer = m
	}
	s.mailer = mailer
	bytes, _ := blobs.(account.Blobs) // disk and S3 storage both read and write bytes
	svc := account.NewService(account.Deps{Store: s.store.Account(), Settings: s.store.Settings(), Mailer: mailer,
		Archive: s.store.Archive(), Blobs: bytes, Clock: clock, Config: s.cfg.accountConfig()})
	if err := svc.Load(ctx); err != nil {
		return nil, fmt.Errorf("accounts: %w", err)
	}
	s.log.Info("server mode", "mode", svc.Mode(), "locked", s.cfg.Accounts.Mode != "", "email", mailer != nil)
	return svc, nil
}

func (s *Server) blobStore(ctx context.Context) (files.BlobStore, checker, http.Handler, error) {
	if !s.cfg.Trial() {
		st, err := s3.New(s3.Config{Endpoint: s.cfg.S3.Endpoint, PublicEndpoint: s.cfg.S3.PublicEndpoint, Region: s.cfg.S3.Region,
			Bucket: s.cfg.S3.Bucket, AccessKey: s.cfg.S3.AccessKey, SecretKey: s.cfg.S3.SecretKey, ChecksumMode: s.cfg.S3.Checksum})
		if err != nil {
			return nil, nil, nil, fmt.Errorf("object storage: %w", err)
		}
		return st, st, nil, nil
	}
	secret, err := s.secret(ctx, "blob_signing_secret")
	if err != nil {
		return nil, nil, nil, err
	}
	key, _ := hex.DecodeString(secret)
	st, err := diskblob.New(diskblob.Config{Dir: s.cfg.BlobDir(), BaseURL: s.cfg.PublicURL, Secret: key})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("local file storage: %w", err)
	}
	s.log.Info("trial mode: files are stored on this server's disk; set CADENZA_S3_BUCKET for real use", "dir", s.cfg.BlobDir())
	return st, st, st.Handler(), nil
}

// senders builds the push providers: Web Push always, Expo and FCM when the
// self-hoster configured their own credentials.
func (s *Server) senders(ctx context.Context) ([]notify.Sender, string, error) {
	pub, err := s.settingOr(ctx, "vapid_public", "")
	if err != nil {
		return nil, "", err
	}
	priv, err := s.settingOr(ctx, "vapid_private", "")
	if err != nil {
		return nil, "", err
	}
	if pub == "" || priv == "" {
		if pub, priv, err = webpush.GenerateVAPIDKeys(); err != nil {
			return nil, "", fmt.Errorf("generate Web Push keys: %w", err)
		}
		st := s.store.Settings()
		if err := st.SetSetting(ctx, "vapid_public", pub); err != nil {
			return nil, "", err
		}
		if err := st.SetSetting(ctx, "vapid_private", priv); err != nil {
			return nil, "", err
		}
	}
	wp, err := webpush.New(webpush.Config{VAPIDPublicKey: pub, VAPIDPrivateKey: priv, Subscriber: s.cfg.VAPIDSubject})
	if err != nil {
		return nil, "", fmt.Errorf("web push: %w", err)
	}
	senders := []notify.Sender{wp}
	if s.cfg.ExpoEnabled {
		senders = append(senders, expopush.New(expopush.Config{AccessToken: s.cfg.ExpoAccessToken}))
	}
	if s.cfg.FCMServiceAccount != "" {
		b, err := os.ReadFile(s.cfg.FCMServiceAccount)
		if err != nil {
			return nil, "", fmt.Errorf("read CADENZA_FCM_SERVICE_ACCOUNT_FILE: %w", err)
		}
		f, err := fcm.New(fcm.Config{ServiceAccountJSON: b})
		if err != nil {
			return nil, "", fmt.Errorf("fcm: %w", err)
		}
		senders = append(senders, f)
	}
	return senders, pub, nil
}

func (s *Server) settingOr(ctx context.Context, key, def string) (string, error) {
	v, err := s.store.Settings().GetSetting(ctx, key)
	if kernel.Is(err, kernel.KindNotFound) {
		return def, nil
	}
	return v, err
}

// secret returns a stored random secret, creating it on first start.
func (s *Server) secret(ctx context.Context, key string) (string, error) {
	v, err := s.settingOr(ctx, key, "")
	if err != nil || v != "" {
		return v, err
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	v = hex.EncodeToString(b)
	return v, s.store.Settings().SetSetting(ctx, key, v)
}

// secure adds security headers to every response.
func (s *Server) secure(next http.Handler) http.Handler {
	csp := s.contentSecurityPolicy()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		if !strings.HasPrefix(r.URL.Path, diskblob.PathPrefix) {
			h.Set("Content-Security-Policy", csp)
		}
		if s.cfg.Secure() {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// contentSecurityPolicy lets the app load files from object storage and run
// agent webpages only inside sandboxed frames.
func (s *Server) contentSecurityPolicy() string {
	storage := ""
	for _, e := range []string{s.cfg.S3.PublicEndpoint, s.cfg.S3.Endpoint} {
		if u, err := url.Parse(e); err == nil && u.Host != "" {
			storage += " " + u.Scheme + "://" + u.Host
			if s.cfg.S3.Bucket != "" {
				storage += " " + u.Scheme + "://*." + u.Host // virtual-host style buckets
			}
			break
		}
	}
	return "default-src 'self'; script-src 'self' 'unsafe-eval' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:" + storage + "; media-src 'self' blob:" + storage + "; connect-src 'self'" + storage + "; " +
		"frame-src 'self' blob: data:; worker-src 'self' blob:; font-src 'self' data:; object-src 'none'; base-uri 'none'; " +
		"frame-ancestors 'none'; form-action 'self'"
}

// Handler is the server's HTTP handler (for tests).
func (s *Server) Handler() http.Handler { return s.handler }

// Run serves until ctx ends, then shuts down gracefully.
func (s *Server) Run(ctx context.Context) error {
	srv := &http.Server{Addr: s.cfg.Addr, Handler: s.handler, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: time.Minute, IdleTimeout: 2 * time.Minute}
	go s.notify.Run(ctx, s.bus)
	go s.pruneEvents(ctx)
	go s.cleanSteps(ctx, s.signinSvc)
	go s.sweep(ctx)
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	s.log.Info("cadenza server listening", "addr", s.cfg.Addr, "public_url", s.cfg.PublicURL, "mode", s.cfg.mode())
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	// ctx is already cancelled here; shutdown needs a fresh deadline of its own.
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) { //nolint:contextcheck // ctx is done; shutdown gets its own deadline
		return err
	}
	return nil
}

// pruneEvents deletes events older than the retention window once a day.
func (s *Server) pruneEvents(ctx context.Context) {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		if n, err := s.store.Events().DeleteEventsBefore(ctx, time.Now().Add(-eventlog.Retention)); err != nil {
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

// sweep deletes archived artifacts past retention and removes deleted
// artifacts for good after their grace period, every hour (ADR-0017).
func (s *Server) sweep(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if res, err := s.library.Sweep(ctx); err != nil {
			s.log.Warn("deletion sweep failed", "error", err)
		} else if res.Expired > 0 || res.Purged > 0 {
			s.log.Info("deletion sweep", "archived_deleted", res.Expired, "purged", res.Purged)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// ResetPassword sets the owner password from the command line.
func (s *Server) ResetPassword(ctx context.Context, password string) error {
	return access.NewService(s.store.Access(), kernel.SystemClock{}, s.bus).ResetPassword(ctx, password)
}

// Close gives up the claim on the database and releases storage.
func (s *Server) Close() error { return errors.Join(s.release(), s.store.Close()) }
