package httpapi_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

func versionAPI(t *testing.T) *httptest.Server {
	e := testkit.New(t)
	srv := httptest.NewServer(httpapi.New(httpapi.Deps{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Sharing: e.Sharing, Legal: e.Legal, Files: e.Files, Catalog: e.Catalog,
		Notify: e.Notify, FileShare: e.FileShare, Events: e.Store.Events(), Bus: e.Bus, Clock: kernel.SystemClock{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "0.3.0", MinCLIVersion: "0.2.0", MinAppVersion: "0.2.5"}))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, url, userAgent string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("User-Agent", userAgent)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestEveryResponseCarriesTheVersions(t *testing.T) {
	srv := versionAPI(t)
	for _, path := range []string{"/api/v1/version", "/api/v1/me", "/api/v1/nope"} {
		h := get(t, srv.URL+path, "curl/8").Header
		if h.Get(spec.HeaderServerVersion) != "0.3.0" || h.Get(spec.HeaderMinCLIVersion) != "0.2.0" || h.Get(spec.HeaderMinAppVersion) != "0.2.5" {
			t.Errorf("%s: headers %v", path, h)
		}
	}
	var v spec.Version
	if err := json.NewDecoder(get(t, srv.URL+"/api/v1/version", "").Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	if v.MinCLIVersion != "0.2.0" || v.MinAppVersion != "0.2.5" || v.Server != "0.3.0" {
		t.Fatalf("version: %+v", v)
	}
}

func TestOldCLIIsRefusedWithTheUpdateCommand(t *testing.T) {
	srv := versionAPI(t)
	res := get(t, srv.URL+"/api/v1/me", "cadenza-cli/0.1.9")
	var e spec.Error
	if err := json.NewDecoder(res.Body).Decode(&e); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusUpgradeRequired || e.Error.Kind != "outdated" || e.Error.Fix != "run: cadenza upgrade" {
		t.Fatalf("%d %+v", res.StatusCode, e)
	}
	// The version call stays open, so `cadenza status` can explain.
	if res := get(t, srv.URL+"/api/v1/version", "cadenza-cli/0.1.9"); res.StatusCode != http.StatusOK {
		t.Fatalf("version: %d", res.StatusCode)
	}
	for _, ua := range []string{"cadenza-cli/0.2.0", "cadenza-cli/dev", "Mozilla/5.0"} {
		if res := get(t, srv.URL+"/api/v1/me", ua); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: %d, want the usual 401", ua, res.StatusCode)
		}
	}
}
