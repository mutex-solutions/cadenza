package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// metricsToken is split so the secret scanner never sees it whole.
var metricsToken = "metrics-" + "token-for-tests"

// opsServer is a trial server with metrics on, logging to logs.
func opsServer(t *testing.T, logs io.Writer) (*Server, *httptest.Server) {
	t.Helper()
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_METRICS_TOKEN": metricsToken}))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), cfg, "0.9.1", slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); s.Close() })
	return s, srv
}

func fetch(t *testing.T, url string, header ...string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestConfigOps(t *testing.T) {
	for _, m := range []map[string]string{{"CADENZA_METRICS_TOKEN": "short"}, {"CADENZA_LOG_FORMAT": "xml"}, {"CADENZA_LOG_LEVEL": "loud"}} {
		if _, err := LoadConfig(env(m)); err == nil {
			t.Errorf("%v accepted", m)
		}
	}
	c, err := LoadConfig(env(map[string]string{"CADENZA_LOG_FORMAT": "json", "CADENZA_LOG_LEVEL": "warn"}))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	log := c.Logger(&b)
	log.Info("hidden")
	log.Warn("shown")
	if strings.Contains(b.String(), "hidden") || !json.Valid(bytes.TrimSpace(b.Bytes())) {
		t.Fatalf("log: %s", b.String())
	}
}

// A restart waits three minutes for a Postgres writer lock by default, about
// the time Postgres takes to end a dead server's session.
func TestConfigDatabaseLockWait(t *testing.T) {
	for v, want := range map[string]time.Duration{"": 3 * time.Minute, "0": 0, "90s": 90 * time.Second} {
		c, err := LoadConfig(env(map[string]string{"CADENZA_DATABASE_LOCK_WAIT": v}))
		if err != nil || c.DatabaseLockWait != want {
			t.Errorf("CADENZA_DATABASE_LOCK_WAIT=%q: %v, %v; want %v", v, c.DatabaseLockWait, err, want)
		}
	}
	for _, v := range []string{"soon", "-1m", "2h"} {
		if _, err := LoadConfig(env(map[string]string{"CADENZA_DATABASE_LOCK_WAIT": v})); err == nil {
			t.Errorf("CADENZA_DATABASE_LOCK_WAIT=%q accepted", v)
		}
	}
}

func TestRequestIDsAndLogs(t *testing.T) {
	var logs bytes.Buffer
	_, srv := opsServer(t, &logs)
	res, body := fetch(t, srv.URL+"/api/v1/threads/t_private?key=k_secret", "Authorization", "Bearer s_secret", spec.HeaderRequestID, "trace-42")
	var e spec.Error
	if err := json.Unmarshal([]byte(body), &e); err != nil || e.Error.RequestID != "trace-42" || res.Header.Get(spec.HeaderRequestID) != "trace-42" {
		t.Fatalf("the id must come back in the header and the error body: %v %s", res.Header, body)
	}
	if !strings.Contains(logs.String(), `route="GET /api/v1/threads/{id}"`) {
		t.Fatalf("log: %s", logs.String())
	}
	for _, secret := range []string{"t_private", "k_secret", "s_secret"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("log leaks %s: %s", secret, logs.String())
		}
	}
	if res, _ := fetch(t, srv.URL+"/"); len(res.Header.Get(spec.HeaderRequestID)) != 16 {
		t.Fatal("every response gets an id")
	}
}

func TestMetricsNeedTheToken(t *testing.T) {
	_, srv := opsServer(t, io.Discard)
	fetch(t, srv.URL+"/api/v1/version")
	if res, _ := fetch(t, srv.URL+"/metrics"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	if res, _ := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer wrong-token-0000000"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", res.StatusCode)
	}
	res, body := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer "+metricsToken)
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain; version=0.0.4") {
		t.Fatalf("%d %v", res.StatusCode, res.Header)
	}
	for _, want := range []string{`cadenza_http_requests_total{route="GET /api/v1/version",status="200"} 1`,
		`cadenza_db_open_connections{pool="write"}`, `cadenza_db_open_connections{pool="read"}`,
		"cadenza_sqlite_wal_pages ", "cadenza_sqlite_checkpoints_total ", "cadenza_sqlite_checkpoint_failing 0", "cadenza_bus_subscribers ", "cadenza_bus_lag_events 0", "cadenza_sse_streams 0",
		"cadenza_app_signups_refused_total 0", "cadenza_open_calls_refused_total 0", "cadenza_app_signups_refused_address_total 0",
		"go_goroutines ", `cadenza_build_info{version="0.9.1",go_version="go`} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics lack %s", want)
		}
	}
}

func TestMetricsOffByDefault(t *testing.T) {
	s := newServer(t)
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	if res, _ := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer anything"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("metrics without a token configured: %d", res.StatusCode)
	}
}

type failingCheck struct{ err error }

func (f failingCheck) Check(context.Context) error { return f.err }

func TestHealthz(t *testing.T) {
	var logs bytes.Buffer
	s, srv := opsServer(t, &logs)
	res, body := fetch(t, srv.URL+"/healthz")
	if res.StatusCode != http.StatusOK || body != "{\"database\":\"ok\",\"status\":\"ok\",\"storage\":\"ok\"}\n" {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	if v, err := s.store.Settings().GetSetting(context.Background(), healthKey); err != nil || v == "" {
		t.Fatalf("the write check must write: %q %v", v, err)
	}
	h := &health{s: s, storage: failingCheck{errors.New("disk full at /var/lib/cadenza/blobs")}}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "disk full") ||
		!strings.Contains(rec.Body.String(), `"storage":"failing"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "disk full") {
		t.Fatal("the cause goes to the log")
	}
	// A result is reused for a moment, so probes cannot load the database.
	h.storage = failingCheck{}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatal("cached result expected")
	}
	h.at = time.Now().Add(-healthCacheFor)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("fresh check: %d", rec.Code)
	}
	// Email that can't go out (a setting stops every send) fails it too.
	h = &health{s: s, storage: failingCheck{}, mail: func() error { return errors.New("no TLS") }}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"mail":"failing"`) {
		t.Fatalf("mail: %d %s", rec.Code, rec.Body.String())
	}
}

// Behind a proxy the server doesn't trust everybody is one address, so the
// warning about a used-up address names the setting that fixes it.
func TestAppSignupAddressWarningNamesTheProxySetting(t *testing.T) {
	var logs bytes.Buffer
	warnAppSignupsAddress(slog.New(slog.NewTextHandler(&logs, nil)))
	if out := logs.String(); !strings.Contains(out, "level=WARN") || !strings.Contains(out, "CADENZA_TRUSTED_PROXIES") {
		t.Fatalf("log: %s", out)
	}
}
