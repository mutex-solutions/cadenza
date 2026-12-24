package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func linkServer(t *testing.T, vars map[string]string) *httptest.Server {
	t.Helper()
	vars["CADENZA_DATA_DIR"] = t.TempDir()
	cfg, err := LoadConfig(env(vars))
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
	return srv
}

func noRedirects(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func TestOldThreadAddressRedirects(t *testing.T) {
	srv := linkServer(t, map[string]string{})
	c := &http.Client{CheckRedirect: noRedirects}
	res, err := c.Get(srv.URL + "/t/t_81")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusPermanentRedirect || res.Header.Get("Location") != "/a/t_81" {
		t.Fatalf("GET /t/t_81: %d to %q", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestWellKnownFiles(t *testing.T) {
	paths := []string{"/.well-known/assetlinks.json", "/.well-known/apple-app-site-association"}
	off := linkServer(t, map[string]string{})
	for _, p := range paths {
		res, err := http.Get(off.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Errorf("unconfigured %s: %d", p, res.StatusCode)
		}
	}
	on := linkServer(t, map[string]string{"CADENZA_ANDROID_APP_ID": "solutions.mutex.cadenza",
		"CADENZA_ANDROID_CERT_SHA256": "AA:BB, CC:DD", "CADENZA_APPLE_APP_ID": "TEAM.solutions.mutex.cadenza"})
	for _, p := range paths {
		res, err := http.Get(on.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		err = json.NewDecoder(res.Body).Decode(&v)
		res.Body.Close()
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/json" || err != nil {
			t.Errorf("%s: %d %q %v", p, res.StatusCode, res.Header.Get("Content-Type"), err)
		}
	}
}

func TestSplitList(t *testing.T) {
	got := splitList(" AA:BB, ,CC:DD ")
	if len(got) != 2 || got[0] != "AA:BB" || got[1] != "CC:DD" || splitList("") != nil {
		t.Fatalf("splitList = %q", got)
	}
}

func TestSecurityTxt(t *testing.T) {
	get := func(srv *httptest.Server) (int, string) {
		res, err := http.Get(srv.URL + "/.well-known/security.txt")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, _ := get(linkServer(t, map[string]string{})); code != 404 {
		t.Errorf("no contact: %d", code)
	}
	code, body := get(linkServer(t, map[string]string{"CADENZA_SUPPORT_URL": "mailto:help@example.com"}))
	if code != 200 || !strings.Contains(body, "Contact: mailto:help@example.com\n") || !strings.Contains(body, "Expires: ") {
		t.Errorf("support link: %d %q", code, body)
	}
	_, body = get(linkServer(t, map[string]string{"CADENZA_SUPPORT_URL": "mailto:help@example.com",
		"CADENZA_SECURITY_CONTACT": "https://example.com/security"}))
	if !strings.Contains(body, "Contact: https://example.com/security\n") {
		t.Errorf("security contact: %q", body)
	}
}
