package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/mail/smtpmail"
	"github.com/mutex-solutions/cadenza/internal/pkg/requestgroup"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Health check limits: each check gets healthTimeout, and a result is
// reused for healthCacheFor, so probing /healthz in a loop cannot load the
// database (the write check takes SQLite's one write lock).
const (
	healthTimeout  = 3 * time.Second
	healthCacheFor = 2 * time.Second
)

// healthKey is the setting the database write check rewrites.
const healthKey = "health_checked_at"

// checker is a part of the server /healthz checks.
type checker interface {
	Check(ctx context.Context) error
}

// health answers /healthz: whether the database reads and writes, the file
// storage works and, when email is set up, no setting stops it. The public answer names each part ok or failing, says
// "slow":"database" while the database works but is too busy for the check, and nothing more; the cause goes to the
// log with the request id.
type health struct {
	s       *Server
	storage checker
	// mail, when email is set up, is the setting that stops every send
	// (nil while none was found).
	mail func() error
	// lastMail, when email is set up, is how the last sending went (smtpmail.Mailer.Last).
	lastMail func() (time.Time, error)
	mu       sync.Mutex
	db       databaseHealth
	at       time.Time
	last     map[string]string
	healthy  bool
}

func (h *health) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts, ok := h.result(r.Context(), w.Header().Get(spec.HeaderRequestID))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusOK
	if !ok {
		status = http.StatusServiceUnavailable
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(parts); err != nil {
		h.s.log.DebugContext(r.Context(), "writing the health answer", "error", err)
	}
}

// result runs the checks, or returns the last result while it is fresh.
// Concurrent probes share one run of the checks.
func (h *health) result(ctx context.Context, requestID string) (map[string]string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.last != nil && time.Since(h.at) < healthCacheFor {
		return h.last, h.healthy
	}
	// Start each check with its whole budget, without making a probe wait
	// for the sum of all the timeouts.
	type part struct {
		name  string
		check func(context.Context) error
		err   error
	}
	slow := false
	database := func(ctx context.Context) (err error) {
		slow, err = h.db.check(ctx, h.s.store)
		return err
	}
	checks := []part{{name: "database", check: database}, {name: "storage", check: h.storage.Check}}
	if h.mail != nil {
		checks = append(checks, part{name: "mail", check: func(context.Context) error { return h.mail() }})
	}
	var workers requestgroup.Group
	for i := range checks {
		workers.Go(func() {
			probe, cancel := context.WithTimeout(context.WithoutCancel(ctx), healthTimeout)
			defer cancel()
			checks[i].err = checks[i].check(probe)
		})
	}
	workers.Wait()
	out, ok := map[string]string{}, true
	for _, c := range checks {
		out[c.name] = "ok"
		switch {
		case c.err == nil:
		case c.name == "database" && slow:
			out["slow"] = c.name
			h.s.log.WarnContext(ctx, "health check slow", "part", c.name, "error", c.err, "request_id", requestID)
		default:
			out[c.name], ok = "failing", false
			h.s.log.WarnContext(ctx, "health check failed", "part", c.name, "error", c.err, "request_id", requestID)
		}
	}
	out["status"] = "ok"
	if !ok {
		out["status"] = "unavailable"
	}
	h.at, h.last, h.healthy = time.Now(), out, ok
	return out, ok
}

// Storage checks the file storage, for admin-status.
func (h *health) Storage(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	return h.storage.Check(ctx)
}

// Mail is how the last email went, for admin-status: the error names the step
// that failed, never an address or the mail server's own words.
func (h *health) Mail() (at time.Time, err error) {
	if h.lastMail == nil {
		return time.Time{}, nil
	}
	if at, err = h.lastMail(); err != nil {
		reason, _ := smtpmail.Summary(err)
		err = errors.New(strings.TrimPrefix(reason, "smtp: "))
	}
	return at, err
}
