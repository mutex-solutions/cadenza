// Package smtpmail sends sign-in email over SMTP with the standard library:
// STARTTLS when the server offers it (required unless the host is local),
// and PLAIN auth when a user is set. It implements access.Mailer.
package smtpmail

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Config is where and as whom to send. An empty Addr means no email.
type Config struct {
	Addr     string // host:port, e.g. smtp.example.com:587
	From     string // e.g. Cadenza <cadenza@example.com>
	User     string
	Password string
}

// Mailer sends mail with one SMTP connection per message.
type Mailer struct {
	cfg  Config
	send func(addr string, a smtp.Auth, from string, to []string, msg []byte) error
	now  func() time.Time
}

var _ access.Mailer = (*Mailer)(nil)

// New returns a mailer; Configured is false when cfg.Addr is empty.
func New(cfg Config) *Mailer {
	return &Mailer{cfg: cfg, send: smtp.SendMail, now: time.Now}
}

// Configured reports whether an SMTP server is set.
func (m *Mailer) Configured() bool { return m.cfg.Addr != "" && m.cfg.From != "" }

// Send delivers one plain-text message. net/smtp upgrades to TLS when the
// server offers STARTTLS and refuses PLAIN auth without TLS except to localhost.
func (m *Mailer) Send(ctx context.Context, msg access.Mail) error {
	if !m.Configured() {
		return kernel.Unavailable("email is not set up").WithFix("set CADENZA_SMTP_ADDR and CADENZA_SMTP_FROM")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.ContainsAny(msg.To+msg.Subject, "\r\n") {
		return kernel.Invalid("a mail header has a line break")
	}
	var auth smtp.Auth
	if m.cfg.User != "" {
		host, _, err := net.SplitHostPort(m.cfg.Addr)
		if err != nil {
			return kernel.Invalid("CADENZA_SMTP_ADDR %q is not host:port", m.cfg.Addr)
		}
		auth = smtp.PlainAuth("", m.cfg.User, m.cfg.Password, host)
	}
	if err := m.send(m.cfg.Addr, auth, envelope(m.cfg.From), []string{msg.To}, m.message(msg)); err != nil {
		return kernel.Unavailable("sending email failed: %v", err).WithFix("check the SMTP settings and the server's log")
	}
	return nil
}

func (m *Mailer) message(msg access.Mail) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n", m.cfg.From, msg.To, msg.Subject, m.now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(strings.ReplaceAll(msg.Text, "\n", "\r\n"))
	return []byte(b.String())
}

// envelope is the bare address of a From header like "Cadenza <a@b.c>".
func envelope(from string) string {
	if i, j := strings.LastIndexByte(from, '<'), strings.LastIndexByte(from, '>'); i >= 0 && j > i {
		return from[i+1 : j]
	}
	return from
}
