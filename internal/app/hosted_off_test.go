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

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// CADENZA_HOSTED=off is a rule of the server, not only of its screens: the
// API refuses Cadenza Hosted before anything leaves.
func TestHostedOffRefusesCadenzaHostedOverHTTP(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cadenza.db")
	seedUpgradedOwner(t, dbPath)
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_PUBLIC_URL": "http://192.168.1.10:8080", "CADENZA_DATA_DIR": dir,
		"CADENZA_DATABASE": "sqlite:" + dbPath, "CADENZA_HOSTED": "off"}))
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

	var v spec.Version
	code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/version", lan: true})
	if code != http.StatusOK || json.Unmarshal(body, &v) != nil || !v.HostedOff {
		t.Fatalf("version: %d %s", code, body)
	}
	code, body = remoteLogin(t, srv)
	var login spec.LoginOutput
	if code != http.StatusOK || json.Unmarshal(body, &login) != nil || login.Token == "" {
		t.Fatalf("login: %d %s", code, body)
	}
	for path, in := range map[string]any{
		"/api/v1/connections": spec.ConnectionStartInput{URL: "https://cadenza.mutex.solutions"},
		"/api/v1/share-hosts": spec.ShareHostInput{URL: "https://cadenza.mutex.solutions", Key: sharingdomain.PrefixHostKey + "k"},
	} {
		b, _ := json.Marshal(in)
		code, body := modeCall(t, srv, modeReq{method: http.MethodPost, path: path, bearer: login.Token, body: b, lan: true})
		if code != http.StatusForbidden || !strings.Contains(string(body), "Cadenza Hosted is turned off on this server") {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
}
