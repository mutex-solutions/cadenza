package app

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// smtpEnv is the environment of a Public server that can send email (never
// used: nothing is sent at start).
func smtpEnv(t *testing.T, extra map[string]string) map[string]string {
	m := map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_PUBLIC_URL": "https://cadenza.example.com", "CADENZA_MODE": "public",
		"CADENZA_SMTP_URL": "smtp://mail.example.com:587", "CADENZA_SMTP_FROM": "Cadenza <cadenza@example.com>"}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestConfigOwnerEmail(t *testing.T) {
	c, err := LoadConfig(env(smtpEnv(t, map[string]string{"CADENZA_OWNER_EMAIL": " Owner@Example.COM "})))
	if err != nil || c.Accounts.OwnerEmail != "owner@example.com" {
		t.Fatalf("owner email = %q, %v", c.Accounts.OwnerEmail, err)
	}
	if _, err := LoadConfig(env(smtpEnv(t, map[string]string{"CADENZA_OWNER_EMAIL": "Owner <owner@example.com>"}))); err == nil {
		t.Fatal("a named address accepted")
	}
	noMail := map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_OWNER_EMAIL": "owner@example.com"}
	if _, err := LoadConfig(env(noMail)); err == nil || !strings.Contains(err.Error(), "CADENZA_SMTP_URL") {
		t.Fatalf("owner email without email: %v", err)
	}
}

// startLog builds a server from vars and returns what it logged at start.
func startLog(t *testing.T, vars map[string]string) (*Server, string) {
	t.Helper()
	cfg, err := LoadConfig(env(vars))
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, logs.String()
}

// A server locked to an owner address makes and prints no setup token, and
// says which address it waits for.
func TestOwnerEmailServerPrintsNoSetupToken(t *testing.T) {
	_, logs := startLog(t, smtpEnv(t, map[string]string{"CADENZA_OWNER_EMAIL": "owner@example.com"}))
	if strings.Contains(logs, access.PrefixSetup) || strings.Contains(logs, "setup_token") {
		t.Fatalf("a setup token was printed: %s", logs)
	}
	if !strings.Contains(logs, "owner_email=owner@example.com") || !strings.Contains(logs, "first signs in") {
		t.Fatalf("the log does not say which address becomes the owner: %s", logs)
	}
	if strings.Contains(logs, "smtp://") {
		t.Fatalf("a secret was logged: %s", logs)
	}
}

// Without the setting the token is printed, and the log and the banner don't
// say a Public server can be set up without it.
func TestServerWithoutOwnerEmailPrintsTheSetupToken(t *testing.T) {
	s, before := startLog(t, smtpEnv(t, nil))
	if strings.Contains(before, access.PrefixSetup) || strings.Contains(before, "setup_token") {
		t.Error("logged a setup token before listening")
	}
	var b bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&b, nil))
	s.serve = func(_ *http.Server, listening func()) error {
		listening()
		return http.ErrServerClosed
	}
	_ = s.Run(t.Context())
	logs := b.String()
	if !strings.Contains(logs, "setup_token="+access.PrefixSetup) || strings.Contains(logs, "open it on this computer") {
		t.Fatalf("the log must ask for the setup token: %s", logs)
	}
	var banner bytes.Buffer
	PrintAddresses(&banner, s.cfg, s.setupToken, true)
	if text := banner.String(); !strings.Contains(text, "Paste this setup token when asked:\n  "+s.setupToken) || strings.Contains(text, "On this computer open") {
		t.Fatalf("the banner must ask for the setup token:\n%s", text)
	}
}

// Once an owner exists the setting does nothing but a notice when the
// owner's address is another.
func TestOwnerEmailAfterSetupOnlyLogsANotice(t *testing.T) {
	vars := smtpEnv(t, nil)
	s, _ := startLog(t, vars)
	if err := s.ResetPassword(context.Background(), "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	vars["CADENZA_OWNER_EMAIL"] = "owner@example.com"
	_, logs := startLog(t, vars)
	if !strings.Contains(logs, "CADENZA_OWNER_EMAIL has no effect") || strings.Contains(logs, "setup_token") {
		t.Fatalf("logs: %s", logs)
	}
}

func TestConfigSignup(t *testing.T) {
	for v, open := range map[string]bool{"": false, "invite": false, " Open ": true} {
		c, err := LoadConfig(env(smtpEnv(t, map[string]string{"CADENZA_SIGNUP": v})))
		if err != nil || c.Accounts.OpenSignup != open {
			t.Fatalf("CADENZA_SIGNUP=%q: open = %v, %v", v, c.Accounts.OpenSignup, err)
		}
	}
	if _, err := LoadConfig(env(smtpEnv(t, map[string]string{"CADENZA_SIGNUP": "anyone"}))); err == nil {
		t.Fatal("an unknown sign-up mode accepted")
	}
	noMail := map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_SIGNUP": "open"}
	if _, err := LoadConfig(env(noMail)); err == nil || !strings.Contains(err.Error(), "CADENZA_SMTP_URL") {
		t.Fatalf("open sign-up without email: %v", err)
	}
}

// A serving server saves its setup token for cadenza-server address; New
// alone (the server's other commands) saves nothing.
func TestServingServerSavesItsSetupToken(t *testing.T) {
	dir := t.TempDir()
	s, _ := startLog(t, map[string]string{"CADENZA_DATA_DIR": dir})
	if ReadSetupToken(dir) != "" {
		t.Fatal("New saved a token")
	}
	s.saveSetupToken()
	if got := ReadSetupToken(dir); got == "" || got != s.setupToken {
		t.Fatalf("saved %q, serving %q", got, s.setupToken)
	}
	if err := os.WriteFile(filepath.Join(dir, SetupTokenFile), []byte("not a token"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ReadSetupToken(dir) != "" {
		t.Fatal("read a file that holds no setup token")
	}
}
