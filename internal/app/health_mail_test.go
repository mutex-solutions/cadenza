package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Admins read which step of the last email failed, not the mail server's own
// words: those can repeat the address. /healthz stays as it is.
func TestAdminsReadWhichStepOfTheLastEmailFailed(t *testing.T) {
	refused := kernel.Unavailable("smtp: the mail server refused the address")
	refused.Err = errors.New("550 mai@example.com unknown")
	when := time.UnixMilli(1_800_000_000_000)
	h := &health{lastMail: func() (time.Time, error) { return when, refused }}
	if at, err := h.Mail(); !at.Equal(when) || err == nil || err.Error() != "the mail server refused the address" {
		t.Fatalf("%v at %v", err, at)
	}
	h.lastMail = func() (time.Time, error) { return when, nil }
	if at, err := h.Mail(); !at.Equal(when) || err != nil {
		t.Fatalf("sent: %v at %v", err, at)
	}
	if at, err := (&health{}).Mail(); !at.IsZero() || err != nil {
		t.Fatalf("not set up: %v at %v", err, at)
	}
}

// An invite that can't be sent shows on the admin's page; before it, email is
// only set up. A mail server that is away is no reason for /healthz to fail.
func TestAnEmailThatFailsShowsInTheAdminStatus(t *testing.T) {
	// Nothing listens on port 1.
	srv, token := storedPublic(t, map[string]string{"CADENZA_SMTP_URL": "smtp://127.0.0.1:1", "CADENZA_SMTP_FROM": "cadenza@example.com"})
	email := func() spec.Check {
		var st spec.ServerStatus
		code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/api/v1/admin/status", bearer: token, lan: true})
		if code != http.StatusOK || json.Unmarshal(body, &st) != nil {
			t.Fatalf("status: %d %s", code, body)
		}
		return st.Email
	}
	if got := email(); got != (spec.Check{Configured: true, OK: true, Detail: "nothing sent since the server started"}) {
		t.Fatalf("before the first email: %+v", got)
	}
	invite := modeReq{method: http.MethodPost, path: "/api/v1/invites", bearer: token, lan: true, body: []byte(`{"email":"tom@acme.dev"}`)}
	if code, body := modeCall(t, srv, invite); code != http.StatusOK {
		t.Fatalf("invite: %d %s", code, body)
	}
	if got := email(); got.OK || got.At == 0 || got.Detail != "connecting to the mail server failed" {
		t.Fatalf("after an email that failed: %+v", got)
	}
	if code, body := modeCall(t, srv, modeReq{method: http.MethodGet, path: "/healthz", lan: true}); code != http.StatusOK {
		t.Fatalf("healthz: %d %s", code, body)
	}
}
