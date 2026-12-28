package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// linksAt is what a server with these settings tells a client that reached it at host.
func linksAt(t *testing.T, cfg Config, host string) spec.LinkPlaces {
	t.Helper()
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	r.Host, r.RemoteAddr = host, "172.17.0.1:50000"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var v spec.Version
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || v.LinksAt == nil {
		t.Fatalf("version: %d %s (%v)", w.Code, w.Body, err)
	}
	return *v.LinksAt
}

func TestVersionSaysWhereLinksPoint(t *testing.T) {
	public := map[string]string{"CADENZA_MODE": "public", "CADENZA_PUBLIC_URL": "https://api.example.com", "CADENZA_WEB_URL": "https://app.example.com"}
	public["CADENZA_DATA_DIR"] = t.TempDir()
	for _, c := range []struct {
		name, host   string
		cfg          Config
		files, pages []string
	}{
		{"at home, by the address the client used", "192.168.1.20:24817", containerConfig(t, nil),
			[]string{"http://192.168.1.20:24817"}, []string{"http://192.168.1.20:24817", "http://localhost:8080"}},
		{"on its own disk", "api.example.com", loaded(t, public),
			[]string{"https://api.example.com"}, []string{"https://api.example.com", "https://app.example.com"}},
	} {
		got := linksAt(t, c.cfg, c.host)
		if !slices.Equal(got.Files, c.files) || !slices.Equal(got.Pages, c.pages) {
			t.Errorf("%s: %+v, want files %v and pages %v", c.name, got, c.files, c.pages)
		}
	}
}

// The address of files in object storage is the one its signed links have,
// whichever way they carry the bucket's name.
func TestFilesAreWhereTheirStorageSignsLinks(t *testing.T) {
	for want, cfg := range map[string]s3.Config{
		"https://files.example.com":                   {Endpoint: "http://rustfs:9000", PublicEndpoint: "https://files.example.com/"},
		"http://192.168.1.5:9000":                     {Endpoint: "http://192.168.1.5:9000"},
		"https://notes.s3.eu-central-1.amazonaws.com": {},
		"https://notes.files.example.com":             {PublicEndpoint: "https://files.example.com"},
	} {
		cfg.Region, cfg.Bucket, cfg.AccessKey, cfg.SecretKey = "eu-central-1", "notes", "k", "s"
		store, err := s3.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		got, err := files.NewService(nil, store, kernel.SystemClock{}).LinkOrigin(context.Background())
		if err != nil || got != want {
			t.Errorf("%q %q: %q (%v), want %q", cfg.Endpoint, cfg.PublicEndpoint, got, err, want)
		}
	}
}

func loaded(t *testing.T, vars map[string]string) Config {
	t.Helper()
	c, err := LoadConfig(env(vars))
	if err != nil {
		t.Fatal(err)
	}
	return c
}
