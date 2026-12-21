package main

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

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A phone asks to connect to a Local server, the server console approves
// its code, and the phone's poll signs it in.
func TestDeviceApprovedFromTheConsole(t *testing.T) {
	cfg, err := app.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": t.TempDir()}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	cfg.Addr = strings.TrimPrefix(srv.URL, "http://")

	phone := api{base: srv.URL}
	var v spec.Version
	phone.call(t, "GET", "/api/v1/version", nil, &v)
	if v.Mode != spec.ModeLocal {
		t.Fatalf("mode %q", v.Mode)
	}
	phone.call(t, "POST", "/api/v1/auth/setup", spec.SetupInput{Password: "correct horse battery"}, nil)
	var none bytes.Buffer
	if err := runDevice(cfg, []string{"list"}, &none); err != nil || !strings.Contains(none.String(), "No phone or browser is waiting") {
		t.Fatalf("empty list: %q, %v", none.String(), err)
	}
	var req spec.DeviceRequestOutput
	phone.call(t, "POST", "/api/v1/trusted-devices/requests", spec.DeviceRequestInput{Name: "Pixel 9"}, &req)

	if err := runDevice(cfg, []string{"approve"}, io.Discard); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("approve without a code: %v", err)
	}
	if err := runDevice(cfg, []string{"list"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := runDevice(cfg, []string{"approve", req.Code}, io.Discard); err != nil {
		t.Fatal(err)
	}
	var poll spec.DevicePollOutput
	res := phone.call(t, "POST", "/api/v1/trusted-devices/requests/"+req.RequestID+"/poll", spec.DevicePollInput{Secret: req.Secret}, &poll)
	session := sessionCookie(res.Cookies())
	if poll.Status != spec.DeviceApproved || session == nil || session.Value != poll.Token {
		t.Fatalf("poll: %+v cookies %v", poll, res.Cookies())
	}
	phone.cookie = session
	phone.call(t, "GET", "/api/v1/me", nil, nil)
	if err := runDevice(cfg, []string{"deny", req.Code}, io.Discard); err == nil {
		t.Fatal("denying an approved code must fail")
	}
}

func TestDeviceCommandAsksTheServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":{"kind":"forbidden","message":"device approval is for servers in Local mode","fix":"log in with the owner password"}}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, app.ConsoleKeyFile), []byte("cz_ck_admin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := app.Config{Mode: spec.ModePublic, DataDir: dir, Addr: strings.TrimPrefix(srv.URL, "http://")}
	if err := runDevice(cfg, []string{"list"}, io.Discard); err == nil || !strings.Contains(err.Error(), "Local mode") {
		t.Fatalf("the server's refusal is reported: %v", err)
	}
	cfg = app.Config{Mode: spec.ModeLocal, DataDir: t.TempDir()}
	if err := runDevice(cfg, []string{"list"}, io.Discard); err == nil || !strings.Contains(err.Error(), "console key") {
		t.Fatalf("no key: %v", err)
	}
}

// Help works anywhere in the command and needs neither a running server nor
// its console key.
func TestDeviceHelp(t *testing.T) {
	cfg := app.Config{Mode: spec.ModeLocal, DataDir: t.TempDir()}
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}, {"approve", "--help"}, {"deny", "-h"}} {
		var out bytes.Buffer
		if err := runDevice(cfg, args, &out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		for _, want := range []string{"approve <code>", "CADENZA_DATA_DIR", "CADENZA_ADDR"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v: help lacks %q:\n%s", args, want, out.String())
			}
		}
	}
}

func TestLoopbackAddr(t *testing.T) {
	for in, want := range map[string]string{":8080": "127.0.0.1:8080", "0.0.0.0:80": "127.0.0.1:80", "[::]:80": "[::1]:80",
		"100.64.0.2:7380": "100.64.0.2:7380"} {
		if got := loopbackAddr(in); got != want {
			t.Errorf("loopbackAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

// api is a client of the test server, signed in once it has a cookie.
type api struct {
	base   string
	cookie *http.Cookie
}

// call makes one API call and fails the test on any status but 2xx.
func (a api) call(t *testing.T, method, path string, in, out any) *http.Response {
	t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(context.Background(), method, a.base+path, body)
	req.Header.Set("Content-Type", "application/json")
	if a.cookie != nil {
		req.AddCookie(a.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, b)
	}
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	return res
}

// sessionCookie is the session cookie among a response's cookies (the CSRF
// cookie comes with it).
func sessionCookie(cs []*http.Cookie) *http.Cookie {
	for _, c := range cs {
		if c.Name == httpapi.CookieName {
			return c
		}
	}
	return nil
}
