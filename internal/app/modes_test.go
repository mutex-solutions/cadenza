package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
	if _, err := os.Stat(filepath.Join(cfg.DataDir, ConsoleKeyFile)); err != nil {
		t.Fatalf("the console key must be written in Public mode too: %v", err)
	}
	token := setupPublicOwner(t, s, srv)
	checkPublicMe(t, srv, token)
	checkPublicServerMode(t, srv, token)
}

// checkPublicVersion checks a request forwarded from a public address is
// answered as Public, not refused as Local mode would.
func checkPublicVersion(t *testing.T, srv *httptest.Server) {
	t.Helper()
	var v spec.Version
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/version", public: true})
	if code != http.StatusOK || json.Unmarshal(body, &v) != nil || v.Mode != spec.ModePublic {
		t.Fatalf("public version: %d %s (%+v)", code, body, v)
	}
}

// setupPublicOwner sets the server up with the token from its log, as a
// Public server asks of every client, also one on its own computer.
func setupPublicOwner(t *testing.T, s *Server, srv *httptest.Server) string {
	t.Helper()
	setup := func(token string) (int, []byte) {
		in, err := json.Marshal(spec.SetupInput{Password: "correct horse battery", SetupToken: token}) //nolint:gosec // test password sent to a test server
		if err != nil {
			t.Fatal(err)
		}
		return modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/auth/setup", body: in})
	}
	var v spec.Version
	if _, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/version"}); json.Unmarshal(body, &v) != nil || !v.SetupTokenNeeded {
		t.Fatalf("version must say that setup needs the token: %s", body)
	}
	if code, body := setup(""); code != http.StatusForbidden {
		t.Fatalf("setup without the token: %d %s", code, body)
	}
	code, body := setup(s.setupToken)
	var login spec.LoginOutput
	if code >= 300 || json.Unmarshal(body, &login) != nil || login.Token == "" {
		t.Fatalf("setup: %d %s", code, body)
	}
	return login.Token
}

func checkPublicMe(t *testing.T, srv *httptest.Server, token string) {
	t.Helper()
	var me spec.Me
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/me", bearer: token, public: true})
	if code != http.StatusOK || json.Unmarshal(body, &me) != nil || me.Mode != spec.ModePublic {
		t.Fatalf("me: %d %s (mode %q)", code, body, me.Mode)
	}
}

func checkPublicServerMode(t *testing.T, srv *httptest.Server, token string) {
	t.Helper()
	var mode spec.ServerMode
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/server/mode", bearer: token, public: true})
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
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/auth/methods", public: true})
	if code != http.StatusOK || json.Unmarshal(body, &methods) != nil || !methods.Password {
		t.Fatalf("methods from a remote browser: %d %s (%+v)", code, body, methods)
	}
	loginBody := []byte(`{"password":"correct horse battery"}`)
	code, body = modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/auth/login", body: loginBody, public: true})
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

// A LAN server started in Public mode (a stored setting on a private
// address) can switch to Local and back while serving: devices can then
// sign in by approval and the console key works, then Public signs in with
// the password again.
func TestRuntimeModeSwitchBothDirections(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cadenza.db")
	seedUpgradedOwner(t, dbPath) // an owner and stored server_mode=public
	cfg, err := LoadConfig(env(map[string]string{
		"CADENZA_PUBLIC_URL": "http://192.168.1.10:8080",
		"CADENZA_DATA_DIR":   dir,
		"CADENZA_DATABASE":   "sqlite:" + dbPath,
	}))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)

	expectMode(t, srv, spec.ModePublic)
	expectMethodsPassword(t, srv, true)
	code, body := remoteLogin(t, srv)
	var login spec.LoginOutput
	if code != http.StatusOK || json.Unmarshal(body, &login) != nil || login.Token == "" {
		t.Fatalf("Public remote login: %d %s", code, body)
	}
	setServerMode(t, srv, login.Token, spec.ModeLocal)
	expectMode(t, srv, spec.ModeLocal)
	expectMethodsPassword(t, srv, false)
	if code, body := remoteLogin(t, srv); code != http.StatusForbidden {
		t.Fatalf("Local remote password login must be refused: %d %s", code, body)
	}
	deviceSignIn(t, srv, readConsoleKey(t, dir))

	setServerMode(t, srv, login.Token, spec.ModePublic)
	expectMode(t, srv, spec.ModePublic)
	expectMethodsPassword(t, srv, true)
	if code, body := remoteLogin(t, srv); code != http.StatusOK {
		t.Fatalf("Public remote login after switching back: %d %s", code, body)
	}
	publicDeviceSignIn(t, srv, login.Token, readConsoleKey(t, dir))
}

// In Public mode a device asks the same way; a signed-in person approves it
// into their own account, and the console key no longer works.
func publicDeviceSignIn(t *testing.T, srv *httptest.Server, token, consoleKey string) {
	t.Helper()
	code, body := modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/trusted-devices/requests",
		body: []byte(`{"name":"tablet","kind":"phone","install_id":"install-0123456789abcdef"}`), lan: true})
	var req spec.DeviceRequestOutput
	if code != http.StatusCreated || json.Unmarshal(body, &req) != nil || req.Code == "" {
		t.Fatalf("device request in Public mode: %d %s", code, body)
	}
	approve, _ := json.Marshal(spec.DeviceCodeInput{Code: req.Code})
	code, body = modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/trusted-devices/approve",
		bearer: consoleKey, body: approve})
	if code != http.StatusUnauthorized {
		t.Fatalf("console approval in Public mode: %d %s", code, body)
	}
	code, body = modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/trusted-devices/approve", bearer: token, body: approve})
	if code != http.StatusOK {
		t.Fatalf("approval by a signed-in browser: %d %s", code, body)
	}
	poll, _ := json.Marshal(map[string]string{"secret": req.Secret})
	code, body = modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/trusted-devices/requests/" + req.RequestID + "/poll",
		body: poll, lan: true})
	var out spec.DevicePollOutput
	if code != http.StatusOK || json.Unmarshal(body, &out) != nil || out.Status != spec.DeviceApproved || out.RefreshToken == "" {
		t.Fatalf("phone's sign-in: %d %s", code, out.Status)
	}
	code, body = modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/me", bearer: out.Token, lan: true})
	if code != http.StatusOK {
		t.Fatalf("the approved phone's token: %d %s", code, body)
	}
}

func expectMethodsPassword(t *testing.T, srv *httptest.Server, want bool) {
	t.Helper()
	var m spec.SigninMethods
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/auth/methods", lan: true})
	if code != http.StatusOK || json.Unmarshal(body, &m) != nil || m.Password != want {
		t.Fatalf("methods password = %v, want %v (%d %s)", m.Password, want, code, body)
	}
}

func remoteLogin(t *testing.T, srv *httptest.Server) (int, []byte) {
	t.Helper()
	body := []byte(`{"password":"correct horse battery"}`)
	return modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/auth/login", body: body, lan: true})
}

func setServerMode(t *testing.T, srv *httptest.Server, token, mode string) {
	t.Helper()
	body, _ := json.Marshal(spec.ServerModeInput{Mode: mode})
	var out spec.ServerMode
	code, raw := modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/server/mode", bearer: token, body: body})
	if code != http.StatusOK || json.Unmarshal(raw, &out) != nil || out.Mode != mode {
		t.Fatalf("set mode %s: %d %s", mode, code, raw)
	}
}

func expectMode(t *testing.T, srv *httptest.Server, want string) {
	t.Helper()
	var v spec.Version
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/version", lan: true})
	if code != http.StatusOK || json.Unmarshal(body, &v) != nil || v.Mode != want {
		t.Fatalf("version mode = %q, want %q (%d %s)", v.Mode, want, code, body)
	}
	if (v.Discovery != nil) != (want == spec.ModeLocal) || (len(v.Addresses) > 0) != (want == spec.ModeLocal) {
		t.Fatalf("%s mode: addresses = %v, discovery = %+v", want, v.Addresses, v.Discovery)
	}
}

func readConsoleKey(t *testing.T, dataDir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dataDir, ConsoleKeyFile))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

// deviceSignIn asks from a LAN device and has the server console approve it.
func deviceSignIn(t *testing.T, srv *httptest.Server, consoleKey string) {
	t.Helper()
	code, body := modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/trusted-devices/requests",
		body: []byte(`{"name":"LAN browser"}`), lan: true})
	var req spec.DeviceRequestOutput
	if code != http.StatusCreated || json.Unmarshal(body, &req) != nil || req.Code == "" {
		t.Fatalf("device request in Local mode: %d %s", code, body)
	}
	approve, _ := json.Marshal(spec.DeviceCodeInput{Code: req.Code})
	code, body = modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/trusted-devices/approve", bearer: consoleKey, body: approve})
	if code != http.StatusOK {
		t.Fatalf("console approve: %d %s", code, body)
	}
	poll, _ := json.Marshal(map[string]string{"secret": req.Secret})
	code, body = modeCall(t, srv, modeReq{method: http.MethodPost, path: "/api/v1/trusted-devices/requests/" + req.RequestID + "/poll",
		body: poll, lan: true})
	var out spec.DevicePollOutput
	if code != http.StatusOK || json.Unmarshal(body, &out) != nil || out.Status != spec.DeviceApproved || out.Token == "" {
		t.Fatalf("device poll: %d %s", code, body)
	}
}

type modeReq struct {
	method, path, bearer string
	body                 []byte
	public, lan          bool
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
	if r.lan {
		req.Header.Set("X-Forwarded-For", "192.168.1.20")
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

func TestDiscoveryDefaultsToStoredMode(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "cadenza.db")
	seedUpgradedOwner(t, db)
	for _, setting := range []string{"", "on"} {
		cfg, err := LoadConfig(env(map[string]string{"CADENZA_ADDR": "192.168.1.20:20123", "CADENZA_DATA_DIR": dir, "CADENZA_DATABASE": "sqlite:" + db, "CADENZA_DISCOVERY": setting}))
		if err != nil {
			t.Fatal(err)
		}
		s, err := New(t.Context(), cfg, "test", slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		want := setting == "on"
		if !s.accounts.Public() || (s.discovery != nil) != want || s.cfg.Discovery != want {
			t.Errorf("setting %q: public=%v, announcer=%v, banner=%v", setting, s.accounts.Public(), s.discovery != nil, s.cfg.Discovery)
		}
		s.Close()
	}
}
