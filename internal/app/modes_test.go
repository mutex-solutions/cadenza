package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// composePublicEnv is the environment shape of deploy/docker-compose.yml
// (a public URL, no CADENZA_MODE), with SQLite and a temp data folder so it
// runs without Postgres or object storage.
func composePublicEnv(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	return map[string]string{
		"CADENZA_PUBLIC_URL":         "https://cadenza.example.com",
		"CADENZA_DATABASE":           "sqlite:" + filepath.Join(dir, "cadenza.db"),
		"CADENZA_DATA_DIR":           dir,
		"CADENZA_S3_ENDPOINT":        "http://seaweedfs:8333",
		"CADENZA_S3_PUBLIC_ENDPOINT": "https://files.cadenza.example.com",
		"CADENZA_S3_BUCKET":          "cadenza",
		"CADENZA_S3_ACCESS_KEY":      "cadenza",
		"CADENZA_S3_SECRET_KEY":      "change-me-to-a-long-secret",
		"CADENZA_VAPID_SUBJECT":      "mailto:you@example.com",
	}
}

// A fresh deployment with the public URL shape from deploy/docker-compose.yml
// (no CADENZA_MODE) must advertise, set up and serve as Public everywhere:
// version, account settings and the public-address refusal all agree.
func TestPublicURLDeployModeIsConsistent(t *testing.T) {
	cfg, err := LoadConfig(env(composePublicEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != spec.ModePublic || cfg.Accounts.Mode != "" {
		t.Fatalf("compose env shape mode: config %q, env %q", cfg.Mode, cfg.Accounts.Mode)
	}
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)

	checkPublicVersion(t, srv)
	token := setupPublicOwner(t, srv)
	checkPublicMe(t, srv, token)
	checkPublicServerMode(t, srv, token)
}

// checkPublicVersion checks a request forwarded from a public address is
// answered as Public, not refused as Local mode would.
func checkPublicVersion(t *testing.T, srv *httptest.Server) {
	t.Helper()
	var v spec.Version
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/v1/version", public: true})
	if code != http.StatusOK || json.Unmarshal(body, &v) != nil || v.Mode != spec.ModePublic {
		t.Fatalf("public version: %d %s (%+v)", code, body, v)
	}
}

func setupPublicOwner(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	setupBody := []byte(`{"password":"correct horse battery"}`)
	code, body := modeCall(t, srv, modeReq{method: http.MethodPost, path: "/v1/auth/setup", body: setupBody})
	var login spec.LoginOutput
	if code >= 300 || json.Unmarshal(body, &login) != nil || login.Token == "" {
		t.Fatalf("setup: %d %s", code, body)
	}
	return login.Token
}

func checkPublicMe(t *testing.T, srv *httptest.Server, token string) {
	t.Helper()
	var me spec.Me
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/v1/me", bearer: token, public: true})
	if code != http.StatusOK || json.Unmarshal(body, &me) != nil || me.Mode != spec.ModePublic {
		t.Fatalf("me: %d %s (mode %q)", code, body, me.Mode)
	}
}

func checkPublicServerMode(t *testing.T, srv *httptest.Server, token string) {
	t.Helper()
	var mode spec.ServerMode
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/v1/server/mode", bearer: token, public: true})
	if code != http.StatusOK || json.Unmarshal(body, &mode) != nil || mode.Mode != spec.ModePublic || mode.Locked {
		t.Fatalf("server mode: %d %s (%+v)", code, body, mode)
	}
}

// An upgraded v0.1 server on a private address has the stored mode public
// (schema 0011_accounts.sql records it when upgrading an owner). It must run
// as Public everywhere: version, me, sign-in methods and password login.
func TestUpgradedPrivateURLHonoursStoredPublicMode(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cadenza.db")
	seedUpgradedOwner(t, dbPath)
	cfg, err := LoadConfig(env(map[string]string{
		"CADENZA_PUBLIC_URL": "http://172.17.0.1:8080",
		"CADENZA_DATA_DIR":   dir,
		"CADENZA_DATABASE":   "sqlite:" + dbPath,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != spec.ModeLocal {
		t.Fatalf("private address fallback mode = %q, want local", cfg.Mode)
	}
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)

	checkPublicVersion(t, srv)
	var methods spec.SigninMethods
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/v1/auth/methods", public: true})
	if code != http.StatusOK || json.Unmarshal(body, &methods) != nil || !methods.Password {
		t.Fatalf("methods from a remote browser: %d %s (%+v)", code, body, methods)
	}
	loginBody := []byte(`{"password":"correct horse battery"}`)
	code, body = modeCall(t, srv, modeReq{method: http.MethodPost, path: "/v1/auth/login", body: loginBody, public: true})
	var login spec.LoginOutput
	if code != http.StatusOK || json.Unmarshal(body, &login) != nil || login.Token == "" {
		t.Fatalf("password login from a remote browser: %d %s", code, body)
	}
	checkPublicMe(t, srv, login.Token)
	checkPublicServerMode(t, srv, login.Token)
}

func seedUpgradedOwner(t *testing.T, dbPath string) {
	t.Helper()
	st, err := sqlite.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	acc := access.NewService(st.Access(), kernel.SystemClock{}, eventlog.NewBus(0))
	if err := acc.Setup(context.Background(), "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	// What migration 0011_accounts.sql records when a v0.1 server upgrades.
	if err := st.Settings().SetSetting(context.Background(), "server_mode", account.ModePublic); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
}

type modeReq struct {
	method, path, bearer string
	body                 []byte
	public               bool
}

func modeCall(t *testing.T, srv *httptest.Server, r modeReq) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(r.method, srv.URL+r.path, bytes.NewReader(r.body))
	if err != nil {
		t.Fatal(err)
	}
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+r.bearer)
	}
	if r.public {
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, b
}
