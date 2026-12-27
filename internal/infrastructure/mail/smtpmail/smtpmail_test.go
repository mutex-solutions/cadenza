package smtpmail

import (
	"bytes"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// New refuses addresses that aren't smtp:// or smtps:// and a missing sender.
func TestNewChecksTheConfig(t *testing.T) {
	bad := []Config{
		{URL: "http://mail.example.com", From: "Cadenza <c@example.com>"},
		{URL: "smtp://", From: "Cadenza <c@example.com>"},
		{URL: "smtp://mail.example.com", From: ""},
		{URL: "smtp://mail.example.com", From: "a\r\nBcc: x@evil.test"},
	}
	for _, c := range bad {
		if _, err := New(c); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
	m, err := New(Config{URL: "smtps://u@mail.example.com", From: "Cadenza <c@example.com>"})
	if err != nil || m.addr != "mail.example.com:465" || !m.implicitTLS || m.user != "u" || !m.Enabled() {
		t.Fatalf("smtps: %+v %v", m, err)
	}
	if m, _ := New(Config{URL: "smtp://mail.example.com", From: "x@example.com"}); m.addr != "mail.example.com:587" || m.implicitTLS {
		t.Fatalf("smtp: %+v", m)
	}
}

// A message has one-line headers (no header injection through the subject)
// and the body in quoted-printable with CRLF line ends.
func TestMessage(t *testing.T) {
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	msg := string(Message("Cadenza <c@example.com>", account.Mail{To: "mai@acme.dev", Subject: "Hi\r\nBcc: x@evil.test", Text: "line one\nline two"}, at))
	head, body, ok := strings.Cut(msg, "\r\n\r\n")
	if !ok {
		t.Fatalf("no header/body split: %q", msg)
	}
	for _, want := range []string{"To: mai@acme.dev", "Content-Transfer-Encoding: quoted-printable", "@example.com>"} {
		if !strings.Contains(head, want) {
			t.Errorf("header lacks %q:\n%s", want, head)
		}
	}
	if strings.Contains(head, "\r\nBcc:") {
		t.Errorf("subject broke into a header:\n%s", head)
	}
	if !strings.Contains(body, "line one\r\nline two") {
		t.Errorf("body = %q", body)
	}
	if Address("Cadenza <c@example.com>") != "c@example.com" {
		t.Errorf("Address = %q", Address("Cadenza <c@example.com>"))
	}
}

// A message with an HTML part is multipart/alternative: the plain text and
// the HTML each in their own part. Without HTML it stays plain text.
func TestMessageWithHTML(t *testing.T) {
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	msg := string(Message("Cadenza <c@example.com>", account.Mail{To: "mai@acme.dev", Subject: "s",
		Text: "plain", HTML: "<p>rich</p>"}, at))
	head, body, ok := strings.Cut(msg, "\r\n\r\n")
	if !ok {
		t.Fatalf("no header/body split: %q", msg)
	}
	if !strings.Contains(head, `Content-Type: multipart/alternative; boundary="`) {
		t.Errorf("not multipart:\n%s", head)
	}
	if !strings.Contains(body, "Content-Type: text/plain") || !strings.Contains(body, "plain") {
		t.Errorf("no text part:\n%s", body)
	}
	if !strings.Contains(body, "Content-Type: text/html") || !strings.Contains(body, "<p>rich</p>") {
		t.Errorf("no html part:\n%s", body)
	}
}

func TestMailboxHeaders(t *testing.T) {
	data := Message("Công ty Hòa Bình <a@example.com>", account.Mail{To: "Thủy <b@example.com>", ReplyTo: "Đức <c@example.com>"}, time.Time{})
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"From": "Công ty Hòa Bình", "To": "Thủy", "Reply-To": "Đức"} {
		value := msg.Header.Get(key)
		if !strings.HasPrefix(value, "=?utf-8?") {
			t.Errorf("%s name not encoded", key)
		}
		if a, err := mail.ParseAddress(value); err != nil || a.Name != want {
			t.Errorf("%s: %q does not give back %q", key, value, want)
		}
	}
	for _, addr := range []string{"nguyễn@example.com", "a@việtnam.vn"} {
		if _, err := New(Config{URL: "smtp://mail.example.com", From: addr}); err == nil {
			t.Errorf("accepted %s", addr)
		}
	}
}

func TestMailboxRejectsLineBreaks(t *testing.T) {
	for _, v := range []string{"Mai\nBcc: x@example.com", "=?utf-8?q?Mai=0D=0ABcc?= <m@example.com>"} {
		if _, err := New(Config{URL: "smtp://mail.example.com", From: v}); err == nil {
			t.Errorf("accepted %q", v)
		}
	}
}
