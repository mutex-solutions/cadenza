package app

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const (
	apiURL = "https://api.cadenza.test"
	webURL = "https://app.cadenza.test"
)

// splitServer is a server whose web app lives on another origin.
func splitServer(t *testing.T, more map[string]string) (*Server, *httptest.Server) {
	t.Helper()
	m := map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_PUBLIC_URL": apiURL, "CADENZA_WEB_URL": webURL,
		"CADENZA_METRICS_TOKEN": metricsToken}
	for k, v := range more {
		m[k] = v
	}
	cfg, err := LoadConfig(env(m))
	if err != nil {
		t.Fatal(err)
	}
	migrated.File(t, filepath.Join(cfg.DataDir, "cadenza.db"))
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); s.Close() })
	return s, srv
}

func do(t *testing.T, method, url string, header ...string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader("{}"))
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res
}

func TestHostedConfig(t *testing.T) {
	bad := []map[string]string{
		{"CADENZA_WEB_URL": "cadenza.example.com"},
		{"CADENZA_CORS_ORIGINS": "https://a.example.com/path"},
		{"CADENZA_CORS_ORIGINS": "ftp://a.example.com"},
		{"CADENZA_TERMS_URL": "https://example.com/terms"},
		{"CADENZA_TERMS_VERSION": "2026-12"},
		{"CADENZA_PRIVACY_URL": "example.com/privacy"},
		{"CADENZA_SUPPORT_URL": "help@example.com"},
		{"CADENZA_SECURITY_CONTACT": "security@example.com"},
		{"CADENZA_SECURITY_CONTACT": "http://example.com/security"},
	}
	for _, m := range bad {
		if _, err := LoadConfig(env(m)); err == nil {
			t.Errorf("%v accepted", m)
		}
	}
	c, err := LoadConfig(env(map[string]string{"CADENZA_PUBLIC_URL": apiURL, "CADENZA_WEB_URL": webURL + "/",
		"CADENZA_CORS_ORIGINS": " https://preview.cadenza.test/ ,", "CADENZA_SUPPORT_URL": "mailto:help@example.com",
		"CADENZA_TERMS_URL": "https://example.com/terms", "CADENZA_TERMS_VERSION": "2026-12"}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Split() || !slices.Equal(c.WebOrigins(), []string{webURL, "https://preview.cadenza.test"}) ||
		!slices.Equal(c.Hosts(), []string{"api.cadenza.test", "app.cadenza.test"}) {
		t.Fatalf("split=%v origins=%v hosts=%v", c.Split(), c.WebOrigins(), c.Hosts())
	}
	one, _ := LoadConfig(env(nil))
	if one.Split() || len(one.WebOrigins()) != 0 || !slices.Equal(one.Hosts(), []string{"localhost"}) {
		t.Fatalf("single shape: split=%v origins=%v hosts=%v", one.Split(), one.WebOrigins(), one.Hosts())
	}
}

func TestSplitServerAllowsOnlyTheWebApp(t *testing.T) {
	_, srv := splitServer(t, nil)
	pre := do(t, http.MethodOptions, srv.URL+"/api/v1/auth/login", "Origin", webURL, "Access-Control-Request-Method", "POST",
		"Access-Control-Request-Headers", "content-type")
	if pre.StatusCode != 204 || pre.Header.Get("Access-Control-Allow-Origin") != webURL ||
		pre.Header.Get("Access-Control-Allow-Credentials") != "true" ||
		!strings.Contains(pre.Header.Get("Access-Control-Allow-Headers"), "Content-Type") ||
		!strings.Contains(pre.Header.Get("Access-Control-Allow-Headers"), "X-Cadenza-CSRF") {
		t.Fatalf("preflight: %d %v", pre.StatusCode, pre.Header)
	}
	get := do(t, http.MethodGet, srv.URL+"/api/v1/version", "Origin", webURL)
	if !strings.Contains(get.Header.Get("Access-Control-Expose-Headers"), "Cadenza-After") {
		t.Fatal("the web app cannot read the change number")
	}
	if get.Header.Get("Access-Control-Allow-Origin") != webURL || !strings.Contains(get.Header.Get("Access-Control-Expose-Headers"), spec.HeaderRequestID) {
		t.Fatalf("simple request: %v", get.Header)
	}
	evil := do(t, http.MethodPost, srv.URL+"/api/v1/auth/logout", "Origin", "https://evil.cadenza.test", "Content-Type", "application/json")
	if evil.StatusCode != 403 || evil.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("write from another origin: %d %v", evil.StatusCode, evil.Header)
	}
	read := do(t, http.MethodGet, srv.URL+"/api/v1/me", "Origin", "https://evil.cadenza.test")
	if read.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("a read without a token from another origin: %d %v", read.StatusCode, read.Header)
	}
	if cli := do(t, http.MethodPost, srv.URL+"/api/v1/pair", "Content-Type", "application/json"); cli.StatusCode >= 300 {
		t.Fatalf("a call without Origin (the CLI) was refused: %d", cli.StatusCode)
	}
}

// The preflight allows every method the API uses, for a while, and only to
// the web app; every API answer varies by Origin.
func TestSplitServerPreflightAndCaching(t *testing.T) {
	_, srv := splitServer(t, nil)
	pre := do(t, http.MethodOptions, srv.URL+"/api/v1/auth/login", "Origin", webURL, "Access-Control-Request-Method", "POST")
	if pre.Header.Get("Access-Control-Max-Age") != corsMaxAge || !slices.Contains(pre.Header.Values("Vary"), "Origin") {
		t.Fatalf("preflight: %d %v", pre.StatusCode, pre.Header)
	}
	// Every method a spec route uses, and PUT for files stored on disk.
	methods := strings.Split(pre.Header.Get("Access-Control-Allow-Methods"), ", ")
	for _, m := range append([]string{http.MethodPut}, endpointMethods()...) {
		if !slices.Contains(methods, m) {
			t.Errorf("preflight does not allow %s", m)
		}
	}
	// Another origin's preflight is for token calls only: never credentials.
	other := do(t, http.MethodOptions, srv.URL+"/api/v1/auth/login", "Origin", "https://evil.cadenza.test", "Access-Control-Request-Method", "POST")
	if other.Header.Get("Access-Control-Allow-Credentials") != "" || strings.Contains(other.Header.Get("Access-Control-Allow-Headers"), "CSRF") {
		t.Fatalf("preflight from another origin: %d %v", other.StatusCode, other.Header)
	}
	// A file an <img> loaded (no Origin, no CORS headers) and cached must not
	// answer the web app's fetch of the same address.
	for _, h := range [][]string{nil, {"Origin", "https://evil.cadenza.test"}, {"Origin", webURL}} {
		if res := do(t, http.MethodGet, srv.URL+"/api/v1/version", h...); !slices.Contains(res.Header.Values("Vary"), "Origin") {
			t.Errorf("no Vary: Origin with %v: %v", h, res.Header)
		}
	}
}

func endpointMethods() []string {
	var out []string
	for _, ep := range spec.Endpoints {
		if !slices.Contains(out, ep.Method) {
			out = append(out, ep.Method)
		}
	}
	return out
}

func TestSplitServerSendsBrowsersToTheWebApp(t *testing.T) {
	_, srv := splitServer(t, nil)
	res := do(t, http.MethodGet, srv.URL+"/a/t_x?from=mail")
	if res.StatusCode != 302 || res.Header.Get("Location") != webURL+"/a/t_x?from=mail" {
		t.Fatalf("redirect: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if res := do(t, http.MethodGet, srv.URL+"/healthz"); res.StatusCode != 200 {
		t.Fatalf("healthz on a split server: %d", res.StatusCode)
	}
	// The /p/ and /s/ pages load the viewer from this server, not the web app's.
	if res := do(t, http.MethodGet, srv.URL+"/viewer/viewer-page.js"); res.StatusCode == 302 {
		t.Fatalf("the viewer on a split server is sent to %s", res.Header.Get("Location"))
	}
}

func TestTakenDownContentAnswers451(t *testing.T) {
	s, srv := splitServer(t, map[string]string{"CADENZA_MODE": "public"})
	ctx := context.Background()
	c, err := sharing.NewCopy("o_owner", "public", sharing.CopyContent{Title: "Plan", Version: 1}, sharing.CopyOrigin{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c.Slug = "abc"
	if err := s.store.Sharing().CreateCopy(ctx, c); err != nil {
		t.Fatal(err)
	}
	rep, err := s.legal.Report(ctx, legal.ReportInput{URL: webURL + "/p/abc", Reason: spec.ReasonMalware, Name: "Ana",
		Email: "ana@example.com", Details: "a trojan"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: spec.ActionDisable}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/p/abc", "/p/abc/file.png"} {
		res, body := fetch(t, srv.URL+p)
		if res.StatusCode != http.StatusUnavailableForLegalReasons || !strings.Contains(body, `<a href="`+webURL+"/report/counter?id="+rep.ID) {
			t.Fatalf("%s: %d %s", p, res.StatusCode, body)
		}
		if !strings.Contains(body, `<meta name="color-scheme" content="light dark">`) {
			t.Fatalf("%s is a white page in dark mode: %s", p, body)
		}
		if !strings.Contains(body, `<meta name="viewport" content="width=device-width`) {
			t.Fatalf("%s is drawn as wide as a desktop on a phone: %s", p, body)
		}
	}
	// Another server that sent the page tells it from one that is up or gone.
	if state, err := hostclient.New(nil, "test").CheckLink(ctx, srv.URL+"/p/abc", ""); err != nil || state != sharing.LinkTakenDown {
		t.Fatalf("the taken-down page reads as %d %v", state, err)
	}
	keptDownForGood(t, s, srv.URL+"/p/abc", rep.ID)
	if res := do(t, http.MethodGet, srv.URL+"/p/other"); res.StatusCode == http.StatusUnavailableForLegalReasons {
		t.Fatal("other content is down too")
	}
	_, metrics := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer "+metricsToken)
	if !strings.Contains(metrics, "cadenza_reports_open 0") || !strings.Contains(metrics, "cadenza_takedowns_restore_due 0") {
		t.Fatalf("metrics lack the report gauges:\n%s", metrics)
	}
}

// Another server that asks for a page's address hears that it is up, down and
// up again once an admin restores it. For a copy sent to a person it hears that
// signed out too, without a word about the copy.
func TestAnotherServerHearsWhenAPageIsRestored(t *testing.T) {
	s, srv := splitServer(t, map[string]string{"CADENZA_MODE": "public"})
	ctx := context.Background()
	for audience, path := range map[string]string{"public": "/p/up", "person": "/s/sent"} {
		c, err := sharing.NewCopy("o_owner", audience, sharing.CopyContent{Title: "Plan", Version: 1}, sharing.CopyOrigin{}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		c.Slug = path[len("/p/"):]
		if err := s.store.Sharing().CreateCopy(ctx, c); err != nil {
			t.Fatal(err)
		}
		want := func(when string, want sharing.LinkState) {
			t.Helper()
			if got, err := hostclient.New(nil, "test").CheckLink(ctx, srv.URL+path, c.ID); err != nil || got != want {
				t.Errorf("%s, %s: %d %v, want %d", path, when, got, err, want)
			}
		}
		want("sent", sharing.LinkUp)
		rep, err := s.legal.Report(ctx, legal.ReportInput{URL: apiURL + path, Reason: spec.ReasonMalware, Name: "Ana",
			Email: "ana@example.com", Details: "a trojan"})
		if err != nil {
			t.Fatal(err)
		}
		for _, step := range []struct {
			action string
			want   sharing.LinkState
		}{{spec.ActionDisable, sharing.LinkTakenDown}, {spec.ActionRestore, sharing.LinkUp}} {
			if _, err := s.legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: step.action}); err != nil {
				t.Fatal(err)
			}
			want(step.action, step.want)
		}
	}
}

// keptDownForGood upholds the takedown of the page at link: it offers no
// counter-notice any more, and other servers still know it is taken down.
func keptDownForGood(t *testing.T, s *Server, link, reportID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := s.legal.Decide(ctx, reportID, legal.DecideReportInput{Action: spec.ActionUphold}); err != nil {
		t.Fatal(err)
	}
	if res, body := fetch(t, link); res.StatusCode != http.StatusUnavailableForLegalReasons || strings.Contains(body, "<a ") ||
		strings.Contains(body, "send a counter-notice") || !strings.Contains(body, reportID) {
		t.Fatalf("kept down for good: %d %s", res.StatusCode, body)
	}
	if state, err := hostclient.New(nil, "test").CheckLink(ctx, link, ""); err != nil || state != sharing.LinkTakenDown {
		t.Fatalf("the page kept down for good reads as %d %v", state, err)
	}
}

// TestAlertsNameRealMetrics keeps the hosted alert rules in step with the
// metrics the server exports.
func TestAlertsNameRealMetrics(t *testing.T) {
	rules, err := os.ReadFile("../../deploy/hosted/monitoring/alerts.yml")
	if err != nil {
		t.Fatal(err)
	}
	_, srv := splitServer(t, nil)
	_, _ = fetch(t, srv.URL+"/api/v1/version") // so the request metrics have a sample
	_, metrics := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer "+metricsToken)
	names := regexp.MustCompile(`\bcadenza_[a-z_]*[a-z]\b`).FindAllString(string(rules), -1)
	if len(names) == 0 {
		t.Fatal("no metrics found in alerts.yml")
	}
	for _, n := range names {
		if !strings.Contains(metrics, "\n"+n+" ") && !strings.Contains(metrics, "\n"+n+"{") {
			t.Errorf("alerts.yml names %s, which /metrics does not export", n)
		}
	}
}

// TestSlowRequestsLeavesOutHeldRoutes: a request the server holds until there
// is an answer is not slow, and one waiting agent must not raise the alert.
func TestSlowRequestsLeavesOutHeldRoutes(t *testing.T) {
	rules, err := os.ReadFile("../../deploy/hosted/monitoring/alerts.yml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`duration_seconds_bucket\{route!~"([^"]+)"\}`).FindStringSubmatch(string(rules))
	if m == nil {
		t.Fatal("SlowRequests leaves out no routes")
	}
	out := regexp.MustCompile("^(?:" + m[1] + ")$")
	held := 0
	for _, e := range spec.Endpoints {
		holds := strings.Contains(e.Summary, "The server holds the ")
		if holds {
			held++
		}
		if route := e.Method + " " + e.Path; holds && !out.MatchString(route) {
			t.Errorf("SlowRequests counts %s, which waits on purpose", route)
		}
	}
	if held == 0 {
		t.Error("no endpoint says that the server holds it: is the text of the spec different now?")
	}
}

func TestBucketCORSOriginsAreTheWebAppsOrigins(t *testing.T) {
	s3 := map[string]string{"CADENZA_S3_BUCKET": "cadenza", "CADENZA_S3_ACCESS_KEY": "k", "CADENZA_S3_SECRET_KEY": "s"}
	with := func(more map[string]string) map[string]string {
		m := maps.Clone(s3)
		maps.Copy(m, more)
		return m
	}
	cases := []struct {
		env  map[string]string
		want []string
	}{
		{with(nil), nil},
		{with(map[string]string{"CADENZA_S3_CORS": "1", "CADENZA_PUBLIC_URL": "http://192.168.1.5:24680/"}), []string{"http://192.168.1.5:24680"}},
		{with(map[string]string{"CADENZA_S3_CORS": "1", "CADENZA_PUBLIC_URL": apiURL, "CADENZA_WEB_URL": webURL,
			"CADENZA_CORS_ORIGINS": apiURL + ",https://preview.cadenza.test"}), []string{apiURL, webURL, "https://preview.cadenza.test"}},
		{map[string]string{"CADENZA_S3_CORS": "1"}, nil},
	}
	for _, tc := range cases {
		c, err := LoadConfig(env(tc.env))
		if err != nil {
			t.Fatal(err)
		}
		if got := c.bucketCORSOrigins(); !slices.Equal(got, tc.want) {
			t.Errorf("%v: origins = %v, want %v", tc.env, got, tc.want)
		}
	}
}
