package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func addressConfig(t *testing.T) app.Config {
	t.Helper()
	cfg, err := app.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_ADDR": ":24817"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// A server waiting for setup: address prints its addresses, the saved setup
// token and the line that pairs a CLI.
func TestAddressShowsTheTokenWhileSetupIsNeeded(t *testing.T) {
	cfg := addressConfig(t)
	if err := os.WriteFile(filepath.Join(cfg.DataDir, app.SetupTokenFile), []byte("cz_setup_abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waiting := func(context.Context, string) (spec.Version, error) { return spec.Version{SetupNeeded: true}, nil }
	var out bytes.Buffer
	if err := runAddress(context.Background(), cfg, nil, &out, waiting); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"http://localhost:24817", "cz_setup_abc", "Cadenza is running"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in:\n%s", want, out.String())
		}
	}

	out.Reset()
	set := func(context.Context, string) (spec.Version, error) { return spec.Version{}, nil }
	if err := runAddress(context.Background(), cfg, nil, &out, set); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "cz_setup_abc") {
		t.Fatalf("a set-up server must not show the old token:\n%s", out.String())
	}
}

// A server not running yet: address still prints where it will answer, and
// says it is not running.
func TestAddressBeforeTheServerRuns(t *testing.T) {
	down := func(context.Context, string) (spec.Version, error) { return spec.Version{}, errors.New("refused") }
	var out bytes.Buffer
	if err := runAddress(context.Background(), addressConfig(t), []string{"--wait", "0"}, &out, down); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "not running yet") || !strings.Contains(out.String(), "http://localhost:24817") {
		t.Fatalf("out:\n%s", out.String())
	}
	if err := runAddress(context.Background(), addressConfig(t), []string{"--wait", "soon"}, io.Discard, down); err == nil {
		t.Fatal("a bad --wait was accepted")
	}
}

// With no CADENZA_ADDR, the first address call picks and saves the port the
// server then uses; later calls keep it.
func TestAddressPicksThePortOnce(t *testing.T) {
	dir := t.TempDir()
	cfg, _ := app.LoadConfig(func(k string) string { return map[string]string{"CADENZA_DATA_DIR": dir}[k] })
	if err := cfg.FirstListen(); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(filepath.Join(dir, app.ListenFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.FirstListen(); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(filepath.Join(dir, app.ListenFile))
	if !bytes.Equal(first, again) {
		t.Fatalf("port changed: %s then %s", first, again)
	}
}

func TestHTTPVersionReadsTheServer(t *testing.T) {
	cfg := addressConfig(t)
	s, err := app.New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	v, err := httpVersion(context.Background(), srv.URL)
	if err != nil || !v.SetupNeeded {
		t.Fatalf("version %+v, %v", v, err)
	}
}

// Anything may answer at the server's address: of an answer that is no
// version, only the status number is repeated.
func TestHTTPVersionRepeatsOnlyTheStatusNumber(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		c, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		_, _ = io.WriteString(c, "HTTP/1.1 503 all is well\x1b]0;hello\x07\r\nContent-Length: 0\r\n\r\n")
	}))
	defer srv.Close()
	_, err := httpVersion(t.Context(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "503") || strings.Contains(err.Error(), "all is well") || strings.ContainsAny(err.Error(), "\x1b\x07") {
		t.Fatalf("%q", err)
	}
}
