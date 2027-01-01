package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"syscall"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/mail/smtpmail"
	"github.com/mutex-solutions/cadenza/internal/pkg/connlimit"
)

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
	srv := httpServer(requestCtx, s.cfg.Addr, requests)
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
	start(func(ctx context.Context) { s.cleanSteps(ctx, s.signinSvc, s.accessSvc) })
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
	workers.Go(func() {
		errc <- s.serve(srv, func() {
			s.log.Info("cadenza server listening", s.listening()...)
			s.saveSetupToken()
			if s.banner != nil {
				PrintAddresses(s.banner, s.cfg, s.setupToken, true)
			}
			close(listening)
		})
	})
	start(func(ctx context.Context) { s.store.SearchFill().Run(ctx, s.log) })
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
	unsent := s.signinSvc.RunMail(ctx, func(err error) {
		// The mail server's own words can repeat the address: log the step, the code and our word for the cause only.
		if errors.Is(err, smtpmail.ErrNoTLS) {
			s.log.Error("no email can be sent: the mail server offers no TLS and isn't on this computer; "+
				"the apps and /healthz now say email is failing", "fix", smtpmail.ErrNoTLS.Fix)
			return
		}
		reason, code := smtpmail.Summary(err)
		s.log.Warn("sending a sign-in email failed", "reason", reason, "smtp_code", code, "cause", smtpmail.Cause(err))
	})
	if unsent > 0 {
		s.log.Warn("the server stopped before sign-in emails were sent", "emails", unsent)
	}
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

func httpServer(requestCtx context.Context, addr string, requests http.Handler) *http.Server {
	// The request line counts too. For HTTP/1, net/http allows another 4 KiB for buffering.
	return &http.Server{Addr: addr, Handler: requests, MaxHeaderBytes: 64 << 10,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, IdleTimeout: 2 * time.Minute,
		BaseContext: func(net.Listener) context.Context { return requestCtx }}
}

// listenAndServe calls listening once the address is taken.
func listenAndServe(srv *http.Server, listening func()) error {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", cmp.Or(srv.Addr, ":http"))
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) {
			_, port, _ := net.SplitHostPort(srv.Addr)
			return fmt.Errorf("port %s is already in use; stop the program using it or choose another port in CADENZA_ADDR (%w)", port, err)
		}
		return fmt.Errorf("cannot listen on %q; check CADENZA_ADDR (for example, 127.0.0.1:24411): %w", srv.Addr, err)
	}
	listening()
	return connlimit.Serve(srv, ln)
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

// listening is what the start-up log line says. The address a container
// made up for itself (localhost at its own port) is left out: nobody opens it.
func (s *Server) listening() []any {
	attrs := []any{"addr", s.cfg.Addr}
	if !s.cfg.autoURL || s.cfg.ownInterfaces() {
		attrs = append(attrs, "public_url", s.cfg.PublicURL)
	}
	return append(attrs, "mode", s.accounts.Mode())
}
