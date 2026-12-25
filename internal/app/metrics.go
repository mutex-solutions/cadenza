package app

import (
	"context"
	"crypto/subtle"
	"net/http"
	"runtime"
	"sort"

	"github.com/mutex-solutions/cadenza/internal/adapters/observe"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
)

// metrics answers /metrics in the Prometheus text format. It is off unless
// CADENZA_METRICS_TOKEN is set, and then needs that token as a Bearer
// token: request counts by route can tell an outsider how the server is
// used, and a reverse proxy makes every request look local, so "local
// only" would protect nothing.
type metrics struct {
	s        *Server
	token    string
	requests *observe.Requests
	streams  func() int64
	// mails is how many emails were sent and how many attempts failed since
	// the start; nil without a mail server.
	mails   func() (sent, failed uint64)
	version string
}

func (m *metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if m.token == "" {
		http.NotFound(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+m.token)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := m.requests.WriteTo(w); err != nil {
		m.s.log.Debug("writing metrics", "error", err)
		return
	}
	fams := append(m.families(), m.legalFamilies(r.Context())...)
	if err := observe.WriteFamilies(w, append(fams, m.growthFamilies(r.Context())...)); err != nil {
		m.s.log.Debug("writing metrics", "error", err)
	}
}

// mailCounter is a mailer that counts what it sent (the SMTP mailer).
type mailCounter interface {
	Sent() (sent, failed uint64)
}

// families are the values read at scrape time.
func (m *metrics) families() []observe.Family {
	bus := m.s.bus.Stats()
	g := func(name, help string, v float64) observe.Family {
		return observe.Family{Name: name, Type: "gauge", Help: help, Samples: []observe.Sample{{Value: v}}}
	}
	fams := append(m.poolFamilies(), m.walFamilies()...)
	return append(fams,
		g("cadenza_bus_subscribers", "Live event bus subscriptions (streams, waiting agents, notifications).", float64(bus.Subscribers)),
		g("cadenza_bus_open_batches", "Writes whose transaction has not ended.", float64(bus.OpenBatches)),
		g("cadenza_bus_held_events", "Events held until an earlier number settles.", float64(bus.Held)),
		g("cadenza_bus_lag_events", "Events committed but not yet delivered to subscribers.", float64(bus.Lag)),
		observe.Family{Name: "cadenza_bus_lagged_subscriptions_total", Type: "counter",
			Help: "Subscriptions dropped for falling behind.", Samples: []observe.Sample{{Value: float64(bus.Lagged)}}},
		g("cadenza_sse_streams", "Open live streams (/api/v1/stream).", float64(m.streams())),
		observe.Family{Name: "cadenza_open_calls_refused_total", Type: "counter",
			Help:    "Streams and waits refused because their account held too many open.",
			Samples: []observe.Sample{{Value: float64(m.s.api.OpenCallsRefused())}}},
		observe.Family{Name: "cadenza_app_signups_refused_total", Type: "counter",
			Help:    "Sign-ups from the phone app refused because the hour's server-wide limit was used.",
			Samples: []observe.Sample{{Value: float64(m.s.signinSvc.AppSignupsRefused())}}},
		observe.Family{Name: "cadenza_app_signups_refused_address_total", Type: "counter",
			Help:    "Sign-ups from the phone app refused because their address used its own hourly limit.",
			Samples: []observe.Sample{{Value: float64(m.s.signinSvc.AppSignupsRefusedForAddress())}}},
		g("go_goroutines", "Goroutines that currently exist.", float64(runtime.NumGoroutine())),
		observe.Family{Name: "cadenza_build_info", Type: "gauge", Help: "The running build; always 1.",
			Samples: []observe.Sample{{Labels: []string{"version", m.version, "go_version", runtime.Version()}, Value: 1}}},
	)
}

// legalFamilies are the reports waiting for the operator, for alerts: a
// takedown notice, or a report from someone who blocked a sender, must get a
// decision, and a counter-noticed takedown must be restored once its waiting
// period ends.
func (m *metrics) legalFamilies(ctx context.Context) []observe.Family {
	open, due, err := m.s.legal.Counts(ctx)
	if err != nil {
		m.s.log.Warn("counting reports for metrics", "error", err)
		return nil
	}
	reported, err := m.s.accounts.CountOpenReports(ctx)
	if err != nil {
		m.s.log.Warn("counting reports for metrics", "error", err)
		return nil
	}
	return []observe.Family{
		{Name: "cadenza_reports_open", Type: "gauge", Help: "Reports waiting for the operator's decision.",
			Samples: []observe.Sample{{Value: float64(open) + float64(reported)}}},
		{Name: "cadenza_takedowns_restore_due", Type: "gauge",
			Help:    "Counter-noticed takedowns whose waiting period ended: restore them or record the court case.",
			Samples: []observe.Sample{{Value: float64(due)}}},
	}
}

// growthFamilies are what open sign-up can be abused for: accounts, email
// and storage. An alert on a sudden rise tells the operator before the mail
// server's reputation or the disk is spent.
func (m *metrics) growthFamilies(ctx context.Context) []observe.Family {
	var sent, failed uint64
	if m.mails != nil {
		sent, failed = m.mails()
	}
	fams := []observe.Family{{Name: "cadenza_emails_total", Type: "counter", Help: "Emails since the start: taken by the mail server, or failed.",
		Samples: []observe.Sample{{Labels: []string{"result", "sent"}, Value: float64(sent)}, {Labels: []string{"result", "failed"}, Value: float64(failed)}}}}
	accounts, bytes, err := m.s.accounts.Totals(ctx)
	if err != nil {
		m.s.log.Warn("counting accounts for metrics", "error", err)
		return fams
	}
	return append(fams,
		observe.Family{Name: "cadenza_accounts", Type: "gauge", Help: "Accounts on this server.", Samples: []observe.Sample{{Value: float64(accounts)}}},
		observe.Family{Name: "cadenza_stored_bytes", Type: "gauge", Help: "Bytes of files that count against the accounts' storage limits.",
			Samples: []observe.Sample{{Value: float64(bytes)}}})
}

// walReporter is a store that checkpoints a write-ahead log (SQLite).
type walReporter interface {
	WALStats() (sqlite.WALStats, bool)
}

// walFamilies are SQLite's checkpointer counters; none for Postgres or an
// in-memory database.
func (m *metrics) walFamilies() []observe.Family {
	w, ok := m.s.store.(walReporter)
	if !ok {
		return nil
	}
	st, ok := w.WALStats()
	if !ok {
		return nil
	}
	failing := 0.0
	if st.Failing {
		failing = 1
	}
	one := func(name, typ, help string, v float64) observe.Family {
		return observe.Family{Name: name, Type: typ, Help: help, Samples: []observe.Sample{{Value: v}}}
	}
	return []observe.Family{
		one("cadenza_sqlite_wal_pages", "gauge", "Pages in the SQLite write-ahead log at the last checkpoint.", float64(st.LogPages)),
		one("cadenza_sqlite_checkpoints_total", "counter", "SQLite checkpoint passes.", float64(st.Checkpoints)),
		one("cadenza_sqlite_wal_restarts_total", "counter", "Times the SQLite write-ahead log was restarted.", float64(st.Restarts)),
		one("cadenza_sqlite_checkpoint_failures_total", "counter", "SQLite checkpoint passes that failed.", float64(st.Failures)),
		one("cadenza_sqlite_checkpoint_failing", "gauge", "1 while the last SQLite checkpoint failed.", failing),
	}
}

// poolFamilies are the database connection pools, one sample per pool.
func (m *metrics) poolFamilies() []observe.Family {
	pools := m.s.store.PoolStats()
	names := make([]string, 0, len(pools))
	for n := range pools {
		names = append(names, n)
	}
	sort.Strings(names)
	fam := func(name, typ, help string, v func(string) float64) observe.Family {
		f := observe.Family{Name: name, Type: typ, Help: help}
		for _, n := range names {
			f.Samples = append(f.Samples, observe.Sample{Labels: []string{"pool", n}, Value: v(n)})
		}
		return f
	}
	return []observe.Family{
		fam("cadenza_db_open_connections", "gauge", "Open database connections.", func(n string) float64 { return float64(pools[n].OpenConnections) }),
		fam("cadenza_db_in_use_connections", "gauge", "Database connections in use.", func(n string) float64 { return float64(pools[n].InUse) }),
		fam("cadenza_db_idle_connections", "gauge", "Idle database connections.", func(n string) float64 { return float64(pools[n].Idle) }),
		fam("cadenza_db_max_open_connections", "gauge", "Most connections the pool may open.", func(n string) float64 { return float64(pools[n].MaxOpenConnections) }),
		fam("cadenza_db_wait_count_total", "counter", "Times a query waited for a free connection.", func(n string) float64 { return float64(pools[n].WaitCount) }),
		fam("cadenza_db_wait_duration_seconds_total", "counter", "Time spent waiting for a free connection.", func(n string) float64 { return pools[n].WaitDuration.Seconds() }),
	}
}
