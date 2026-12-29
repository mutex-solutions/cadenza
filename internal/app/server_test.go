package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadConfigDefaults(t *testing.T) {
	c, err := LoadConfig(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != "" || !c.AutoListen() || c.PublicURL != "http://localhost" || c.Database != "sqlite:./data/cadenza.db" || !c.Trial() || c.Secure() {
		t.Fatalf("defaults %+v", c)
	}
	if c.ExpoEnabled {
		t.Fatal("Expo is off unless configured")
	}
}

func TestSSOAllowTrialSettings(t *testing.T) {
	c, err := LoadConfig(env(map[string]string{"CADENZA_SSO_ALLOW_HTTP": "1", "CADENZA_SSO_ALLOW_LOOPBACK": "1"}))
	if err != nil || !c.SSOAllowHTTP || !c.SSOAllowLoopback {
		t.Fatalf("SSO trial settings: %+v %v", c, err)
	}
	d, err := LoadConfig(env(nil))
	if err != nil || d.SSOAllowHTTP || d.SSOAllowLoopback {
		t.Fatalf("SSO trial settings must be off by default: %+v %v", d, err)
	}
}

func TestLoadConfigValidation(t *testing.T) {
	bad := []map[string]string{
		{"CADENZA_PUBLIC_URL": "cadenza.example.com"},
		{"CADENZA_DATABASE": "mysql://x"},
		{"CADENZA_S3_BUCKET": "b"},
		{"CADENZA_S3_CHECKSUM": "md5"},
	}
	for _, m := range bad {
		if _, err := LoadConfig(env(m)); err == nil {
			t.Errorf("%v accepted", m)
		}
	}
	c, err := LoadConfig(env(map[string]string{"CADENZA_PUBLIC_URL": "https://c.example.com/", "CADENZA_S3_BUCKET": "b",
		"CADENZA_S3_ACCESS_KEY": "a", "CADENZA_S3_SECRET_KEY": "s", "CADENZA_EXPO_ACCESS_TOKEN": "t", "CADENZA_DATABASE": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "https://c.example.com" || !c.Secure() || c.Trial() || !c.ExpoEnabled {
		t.Fatalf("config %+v", c)
	}
}

func newServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_DISCOVERY": "off"}))
	if err != nil {
		t.Fatal(err)
	}
	migrated.File(t, filepath.Join(dir, "cadenza.db"))
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestServerWiresEverything(t *testing.T) {
	s := newServer(t)
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	for path, want := range map[string]int{"/healthz": 200, "/api/v1/version": 200, "/": 200, "/a/t_abc": 200, "/t/t_abc": 200, "/api/v1/me": 401, "/api/mcp": 401,
		// Apps and CLIs from before /api are told to update.
		"/v1/version": http.StatusUpgradeRequired, "/mcp": http.StatusUpgradeRequired} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("GET %s: %d, want %d", path, res.StatusCode, want)
		}
		if res.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("GET %s: security headers missing", path)
		}
	}
	// Trial mode serves blobs from the server itself.
	res, _ := http.Get(srv.URL + "/blob/" + strings.Repeat("a", 64))
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("unsigned blob request: %d", res.StatusCode)
	}
}

func TestSecretsPersistAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	cfg, _ := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": dir}))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s1, err := New(context.Background(), cfg, "test", log)
	if err != nil {
		t.Fatal(err)
	}
	pub1 := s1.notify.Config().VAPIDPublicKey
	s1.Close()
	s2, err := New(context.Background(), cfg, "test", log)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if pub1 == "" || s2.notify.Config().VAPIDPublicKey != pub1 {
		t.Fatal("Web Push keys must be generated once and kept")
	}
	if err := s2.ResetPassword(context.Background(), "a long new password"); err != nil {
		t.Fatal(err)
	}
}

func TestCSPAllowsObjectStorage(t *testing.T) {
	s := &Server{cfg: Config{S3: S3Config{PublicEndpoint: "https://s3.example.com", Bucket: "b"}}}
	csp := s.contentSecurityPolicy(false, nil)
	if !strings.Contains(csp, "connect-src 'self' https://s3.example.com") || !strings.Contains(csp, "img-src 'self' data: blob: https://s3.example.com") {
		t.Fatalf("csp %q", csp)
	}
}

// Without an endpoint the bucket is on AWS: the policy names where its links
// point, whichever way they carry the bucket's name.
func TestCSPAllowsABucketOnAWS(t *testing.T) {
	for _, bucket := range []string{"cadenza-files", "files.example.com"} {
		for _, region := range []string{"us-east-1", "cn-north-1"} {
			cfg, err := LoadConfig(env(map[string]string{"CADENZA_S3_BUCKET": bucket, "CADENZA_S3_REGION": region,
				"CADENZA_S3_ACCESS_KEY": "k", "CADENZA_S3_SECRET_KEY": "s"}))
			if err != nil {
				t.Fatal(err)
			}
			store, err := s3.New(s3.Config{Region: region, Bucket: bucket, AccessKey: "k", SecretKey: "s"})
			if err != nil {
				t.Fatal(err)
			}
			link, err := store.PresignGet(context.Background(), strings.Repeat("a", 64), media.TypeWebP, "a.webp", time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(link.URL)
			csp := (&Server{cfg: cfg}).contentSecurityPolicy(false, nil)
			for _, want := range []string{"img-src 'self' data: blob: ", "media-src 'self' blob: "} {
				if want += u.Scheme + "://" + u.Host + ";"; !strings.Contains(csp, want) {
					t.Errorf("%s in %s: csp %q lacks %q", bucket, region, csp, want)
				}
			}
		}
	}
}

// With web sources on, the web app can call the servers it may add: https
// anywhere, http only on this computer. Pictures and video load only from
// this server, its storage and the servers added. Off, it reaches only itself.
func TestCSPAllowsWebSources(t *testing.T) {
	added := []string{"https://other.example"}
	on := (&Server{cfg: Config{WebSources: true, S3: S3Config{Endpoint: "https://s3.example.com"}}}).contentSecurityPolicy(false, added)
	for _, want := range []string{" https: http://localhost:* http://127.0.0.1:*; frame-src",
		"img-src 'self' data: blob: https://s3.example.com https://other.example;",
		"media-src 'self' blob: https://s3.example.com https://other.example;"} {
		if !strings.Contains(on, want) {
			t.Errorf("csp with web sources %q lacks %q", on, want)
		}
	}
	if off := (&Server{cfg: Config{}}).contentSecurityPolicy(false, added); strings.Contains(off, "https:") {
		t.Fatalf("csp without web sources %q", off)
	}
}

// The policy sent with the page follows the servers the browser says it added.
func TestCSPFollowsTheServersAddedInTheBrowser(t *testing.T) {
	srv := httptest.NewServer(newServer(t).Handler())
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	for cookie, want := range map[string]string{"": "img-src 'self' data: blob:;", "cadenza_sources_" + port + "=https://other.example": "img-src 'self' data: blob: https://other.example;"} {
		r, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Cookie", cookie)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, want) {
			t.Errorf("cookie %q: csp %q lacks %q", cookie, csp, want)
		}
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	s := newServer(t)
	s.cfg.Addr = "127.0.0.1:0"
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// blockingSender holds one notification send until released, so the test
// can observe that Run waits for its worker before returning.
type blockingSender struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockingSender) Provider() string { return notify.ProviderWebPush }

func (b *blockingSender) Send(context.Context, json.RawMessage, notify.Message) (notify.Result, error) {
	close(b.started)
	<-b.release
	return notify.Result{}, nil
}

type zeroNeeds struct{}

func (zeroNeeds) NeedsYou(context.Context, kernel.OwnerID) (int, error) { return 0, nil }

type fixedSeq int64

func (s fixedSeq) AppendEvent(_ context.Context, e *eventlogdomain.Event) error {
	e.Seq = int64(s)
	return nil
}

func (s fixedSeq) AppendEventForAll(ctx context.Context, e, _ eventlogdomain.Event) ([]eventlogdomain.Event, error) {
	err := s.AppendEvent(ctx, &e)
	return []eventlogdomain.Event{e}, err
}

// Run must not return (and let main close the database) while a
// notification worker is still finishing.
func TestRunWaitsForNotificationWorkers(t *testing.T) {
	s := newServer(t)
	s.cfg.Addr = "127.0.0.1:0"
	sender := &blockingSender{started: make(chan struct{}), release: make(chan struct{})}
	svc := notify.NewService(notify.Deps{Repo: s.store.Notify(), Senders: []notify.Sender{sender}, Counter: zeroNeeds{},
		Events: s.store.Events(), Clock: kernel.SystemClock{}, Log: s.log})
	s.notify = svc
	owner := kernel.OwnerID("o_worker_test")
	if _, err := svc.Register(context.Background(), owner, "", notify.DeviceInput{Provider: notify.ProviderWebPush,
		Token: json.RawMessage(`{"endpoint":"https://push.test/1"}`), Name: "Test"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for s.bus.Len() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("notify never subscribed to the bus")
		}
		time.Sleep(time.Millisecond)
	}
	batch := s.bus.Batch()
	if _, err := batch.Append(ctx, fixedSeq(1), eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventDeviceSignedIn}); err != nil {
		t.Fatal(err)
	}
	batch.Commit()
	select {
	case <-sender.started:
	case <-time.After(2 * time.Second):
		t.Fatal("the notification worker never started its send")
	}
	cancel()
	select {
	case err := <-done:
		t.Fatalf("Run returned before its worker stopped: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(sender.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after its worker stopped")
	}
}

func TestRunStopsWithTheWriterLossError(t *testing.T) {
	s := newServer(t)
	s.cfg.Addr = "127.0.0.1:0"
	lost := make(chan error, 1)
	s.writerLost = lost
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	want := errors.New("lost the database writer lock")
	lost <- want
	select {
	case err := <-done:
		if !errors.Is(err, want) {
			t.Fatalf("Run returned %v, want %v", err, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after the writer lock was lost")
	}
}

func TestSecureSchemeCase(t *testing.T) {
	for _, scheme := range []string{"HTTPS", "hTtPs", "http"} {
		c := Config{PublicURL: scheme + "://example.com"}
		if c.Secure() != (scheme != "http") {
			t.Errorf("wrong secure setting for %s", scheme)
		}
	}
}
