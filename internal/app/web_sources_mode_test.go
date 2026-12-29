package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// storedPublic is a server on a private address whose stored mode is Public,
// and its owner's token.
func storedPublic(t *testing.T, vars map[string]string) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cadenza.db")
	seedUpgradedOwner(t, dbPath)
	vars["CADENZA_PUBLIC_URL"], vars["CADENZA_DATA_DIR"], vars["CADENZA_DATABASE"] = "http://192.168.1.10:8080", dir, "sqlite:"+dbPath
	cfg, err := LoadConfig(env(vars))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); s.Close() })
	code, body := remoteLogin(t, srv)
	var login spec.LoginOutput
	if code != http.StatusOK || json.Unmarshal(body, &login) != nil {
		t.Fatalf("login: %d %s", code, body)
	}
	return srv, login.Token
}

// expectWebSources checks that the version, the admin's status and the page's
// security policy say the same.
func expectWebSources(t *testing.T, srv *httptest.Server, token, when string, want bool) {
	t.Helper()
	var v spec.Version
	if code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/version", lan: true}); code != http.StatusOK || json.Unmarshal(body, &v) != nil || v.WebSources != want {
		t.Errorf("%s: the version says %v, want %v (%d)", when, v.WebSources, want, code)
	}
	var st spec.ServerStatus
	if code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/admin/status", bearer: token, lan: true}); code != http.StatusOK || json.Unmarshal(body, &st) != nil || st.WebSources != want {
		t.Errorf("%s: the admin's status says %v, want %v (%d)", when, st.WebSources, want, code)
	}
	res := do(t, http.MethodGet, srv.URL+"/", "Cookie", "cadenza_sources_8080=https://other.example")
	policy := res.Header.Get("Content-Security-Policy")
	if policy == "" || strings.Contains(policy, " https: ") != want {
		t.Errorf("%s: the policy is %q, want any https %v", when, policy, want)
	}
}

// Unset, CADENZA_WEB_SOURCES follows the mode the server runs in, also when
// that is a stored one its addresses don't suggest; set, it stays.
func TestWebSourcesFollowTheStoredMode(t *testing.T) {
	srv, token := storedPublic(t, map[string]string{})
	expectWebSources(t, srv, token, "stored Public", false)
	setServerMode(t, srv, token, spec.ModeLocal)
	expectWebSources(t, srv, token, "switched to Local", true)
	setServerMode(t, srv, token, spec.ModePublic)
	expectWebSources(t, srv, token, "switched back", false)

	srv, token = storedPublic(t, map[string]string{"CADENZA_WEB_SOURCES": "on"})
	expectWebSources(t, srv, token, "stored Public, set to on", true)
	srv, token = storedPublic(t, map[string]string{"CADENZA_WEB_SOURCES": "off"})
	setServerMode(t, srv, token, spec.ModeLocal)
	expectWebSources(t, srv, token, "Local, set to off", false)
}
